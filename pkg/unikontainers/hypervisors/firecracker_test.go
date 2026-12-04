// Copyright (c) 2023-2026, Nubificus LTD
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package hypervisors

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/urunc-dev/urunc/pkg/unikontainers/types"
)

const testFCBinary = "/usr/bin/firecracker"

// TestFirecrackerBuildExecCmdSocket verifies Firecracker enables --api-sock
// only when socket_path is set, and restores --no-api otherwise.
func TestFirecrackerBuildExecCmdSocket(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		args           types.ExecArgs
		mustContain    []string
		mustNotContain []string
	}{
		{
			name: "configured SocketPath renders --api-sock and keeps --config-file",
			args: types.ExecArgs{
				UnikernelPath: testKernelPath,
				Command:       testCommand,
				SocketPath:    "/run/urunc/fc.sock",
			},
			mustContain:    []string{"--api-sock /run/urunc/fc.sock", "--config-file"},
			mustNotContain: []string{"--no-api"},
		},
		{
			name: "unset SocketPath restores --no-api and omits --api-sock",
			args: types.ExecArgs{
				UnikernelPath: testKernelPath,
				Command:       testCommand,
				ContainerID:   "abc123",
			},
			mustContain:    []string{"--no-api", "--config-file"},
			mustNotContain: []string{"--api-sock"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			fc := &Firecracker{binary: FirecrackerBinary, binaryPath: testFCBinary}
			out, err := fc.BuildExecCmd(tt.args, &fakeUnikernel{})
			assert.NoError(t, err)
			assert.NotEmpty(t, out)

			assert.Equal(t, testFCBinary, out[0], "binary path must be the first element")
			joined := strings.Join(out, " ")

			for _, want := range tt.mustContain {
				assert.Contains(t, joined, want, "expected %q to be present", want)
			}
			for _, notWant := range tt.mustNotContain {
				assert.NotContains(t, joined, notWant, "expected %q to be absent", notWant)
			}
		})
	}
}

// TestFirecrackerBuildExecCmdVSock verifies the generated config contains a
// vsock device only when vAccel over vsock is requested.
func TestFirecrackerBuildExecCmdVSock(t *testing.T) {
	// Not parallel: BuildExecCmd writes the config to a fixed path in /tmp.
	tests := []struct {
		name      string
		args      types.ExecArgs
		wantVSock bool
	}{
		{
			name: "no vAccel omits the vsock device",
			args: types.ExecArgs{
				UnikernelPath: testKernelPath,
				Command:       testCommand,
			},
			wantVSock: false,
		},
		{
			name: "vAccel over vsock adds the vsock device",
			args: types.ExecArgs{
				UnikernelPath: testKernelPath,
				Command:       testCommand,
				VAccelType:    "vsock",
				VSockDevID:    42,
				VSockDevPath:  "/run/vaccel",
			},
			wantVSock: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fc := &Firecracker{binary: FirecrackerBinary, binaryPath: testFCBinary}
			out, err := fc.BuildExecCmd(tt.args, &fakeUnikernel{})
			assert.NoError(t, err)

			i := slices.Index(out, "--config-file")
			assert.True(t, i >= 0 && i+1 < len(out), "missing --config-file in %v", out)
			data, err := os.ReadFile(out[i+1])
			assert.NoError(t, err)
			var cfg map[string]json.RawMessage
			assert.NoError(t, json.Unmarshal(data, &cfg))

			vsock, ok := cfg["vsock"]
			assert.Equal(t, tt.wantVSock, ok, "config: %s", data)
			if tt.wantVSock {
				assert.JSONEq(t, `{"guest_cid":42,"uds_path":"/run/vaccel/vaccel.sock","vsock_id":"root"}`, string(vsock))
			}
		})
	}
}
