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
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/urunc-dev/urunc/pkg/unikontainers/types"
)

const testCHBinary = "/usr/bin/cloud-hypervisor"

// TestCloudHypervisorBuildExecCmdSocket verifies Cloud Hypervisor emits
// --api-socket only when socket_path is set.
func TestCloudHypervisorBuildExecCmdSocket(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		args           types.ExecArgs
		mustContain    []string
		mustNotContain []string
	}{
		{
			name: "configured SocketPath renders --api-socket on that path",
			args: types.ExecArgs{
				UnikernelPath: testKernelPath,
				Command:       testCommand,
				SocketPath:    "/run/urunc/ch.sock",
			},
			mustContain: []string{"--api-socket path=/run/urunc/ch.sock"},
		},
		{
			name: "unset SocketPath omits --api-socket",
			args: types.ExecArgs{
				UnikernelPath: testKernelPath,
				Command:       testCommand,
				ContainerID:   "abc123",
			},
			mustNotContain: []string{"--api-socket"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ch := &CloudHypervisor{binary: CloudHypervisorBinary, binaryPath: testCHBinary}
			out, err := ch.BuildExecCmd(tt.args, &fakeUnikernel{})
			assert.NoError(t, err)
			assert.NotEmpty(t, out)

			assert.Equal(t, testCHBinary, out[0], "binary path must be the first element")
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

// TestCloudHypervisorBuildExecCmdDisks verifies all block devices follow a
// single --disk flag, since Cloud Hypervisor rejects a repeated --disk.
func TestCloudHypervisorBuildExecCmdDisks(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		blockCli  []types.MonitorBlockArgs
		wantDisks []string
	}{
		{
			name:      "no block devices omits --disk",
			blockCli:  nil,
			wantDisks: nil,
		},
		{
			name:      "one block device",
			blockCli:  []types.MonitorBlockArgs{{ID: "rootfs", Path: "/rootfs.img"}},
			wantDisks: []string{"path=/rootfs.img,id=rootfs"},
		},
		{
			name: "multiple block devices share one --disk",
			blockCli: []types.MonitorBlockArgs{
				{ID: "rootfs", Path: "/rootfs.img"},
				{ID: "vol0", Path: "/dev/loop0"},
				{Path: "/data.img"},
				{ID: "empty", Path: ""},
			},
			wantDisks: []string{"path=/rootfs.img,id=rootfs", "path=/dev/loop0,id=vol0", "path=/data.img"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ch := &CloudHypervisor{binary: CloudHypervisorBinary, binaryPath: testCHBinary}
			out, err := ch.BuildExecCmd(types.ExecArgs{UnikernelPath: testKernelPath}, &fakeUnikernel{blockCli: tt.blockCli})
			assert.NoError(t, err)

			var disks []string
			count := 0
			for i, arg := range out {
				if arg != "--disk" {
					continue
				}
				count++
				for _, v := range out[i+1:] {
					if strings.HasPrefix(v, "--") {
						break
					}
					disks = append(disks, v)
				}
			}
			if tt.wantDisks == nil {
				assert.Zero(t, count, "unexpected --disk in %v", out)
				return
			}
			assert.Equal(t, 1, count, "--disk must appear once in %v", out)
			assert.Equal(t, tt.wantDisks, disks)
		})
	}
}
