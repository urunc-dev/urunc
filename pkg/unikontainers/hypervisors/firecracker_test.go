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
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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

// TestFirecrackerBuildExecCmdDriveReadOnly verifies that BuildExecCmd
// propagates MonitorBlockArgs.IsRO to FirecrackerDrive.IsRO in fc.json.
func TestFirecrackerBuildExecCmdDriveReadOnly(t *testing.T) {
	fc := &Firecracker{binary: FirecrackerBinary, binaryPath: testFCBinary}
	uk := &fakeUnikernel{
		blockCli: []types.MonitorBlockArgs{
			{ID: "rootfs", Path: "/rootfs.ufs", IsRO: false},
			{ID: "FC_URUNIT_CONFIG", Path: "/urunit.conf", IsRO: true},
		},
	}

	_, err := fc.BuildExecCmd(types.ExecArgs{
		UnikernelPath: testKernelPath,
		Command:       testCommand,
	}, uk)
	require.NoError(t, err)

	data, err := os.ReadFile(filepath.Join("/tmp/", FCJsonFilename))
	require.NoError(t, err)

	var cfg FirecrackerConfig
	require.NoError(t, json.Unmarshal(data, &cfg))
	require.Len(t, cfg.Drives, 2)

	assert.Equal(t, "rootfs", cfg.Drives[0].DriveID)
	assert.False(t, cfg.Drives[0].IsRO)
	assert.True(t, cfg.Drives[0].IsRootDev)

	assert.Equal(t, "FC_URUNIT_CONFIG", cfg.Drives[1].DriveID)
	assert.True(t, cfg.Drives[1].IsRO)
	assert.False(t, cfg.Drives[1].IsRootDev)
}
