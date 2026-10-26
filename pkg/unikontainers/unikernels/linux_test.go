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

package unikernels

import (
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urunc-dev/urunc/pkg/unikontainers/types"
)

func TestLinuxCommandStringHostname(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		hostname string
		expected string
	}{
		{name: "container host name", hostname: "claude-code-refactor-1a2b3c4d", expected: "claude-code-refactor-1a2b3c4d"},
		{name: "unset", hostname: "", expected: "urunc"},
		{name: "colon splits ip=", hostname: "a:b", expected: "urunc"},
		{name: "dot ends the host name", hostname: "a.b", expected: "urunc"},
		{name: "blank splits the cmdline", hostname: "a b", expected: "urunc"},
		{name: "vertical tab splits the cmdline", hostname: "a\vb", expected: "urunc"},
		{name: "carriage return splits the cmdline", hostname: "a\rb", expected: "urunc"},
		{name: "no-break space splits the cmdline", hostname: "a\u00a0b", expected: "urunc"},
		{name: "longest the kernel holds", hostname: strings.Repeat("h", 64), expected: strings.Repeat("h", 64)},
		{name: "longer than the kernel holds", hostname: strings.Repeat("h", 65), expected: "urunc"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			l := &Linux{}
			require.NoError(t, l.Init(types.UnikernelParams{
				CmdLine:  []string{"/bin/sh"},
				Hostname: tc.hostname,
				Net: types.NetDevParams{
					IP:      "10.0.0.2",
					Gateway: "10.0.0.1",
					Mask:    "255.255.255.0",
				},
			}))
			cmd, err := l.CommandString()
			require.NoError(t, err)
			assert.Contains(t, cmd, " ip=10.0.0.2::10.0.0.1:255.255.255.0:"+tc.expected+":eth0:off")
		})
	}
}

// TestLinuxUrunitArgs covers the arguments that the kernel command line
// mangles: an empty argument and a literal "--".
func TestLinuxUrunitArgs(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		cmdLine  []string
		expected string
	}{
		{
			name:     "empty argument",
			cmdLine:  []string{"/urunit", "/app", "a", "", "b"},
			expected: "ARC:4\nARV:/app\nARV:a\nARV:\nARV:b\nUCE\n",
		},
		{
			name:     "literal --",
			cmdLine:  []string{"/urunit", "/app", "a", "--", "b", "c"},
			expected: "ARC:5\nARV:/app\nARV:a\nARV:--\nARV:b\nARV:c\nUCE\n",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			l := &Linux{InitrdConf: true, RootFsType: "virtiofs"}
			require.NoError(t, l.parseCmdLine(tc.cmdLine))
			assert.Contains(t, l.buildUrunitConfig(), tc.expected)

			cmd, err := l.CommandString()
			require.NoError(t, err)
			assert.True(t, strings.HasSuffix(cmd, " init=/urunit"), "unexpected command line: %s", cmd)
		})
	}
}

// TestLinuxUrunitLongArgs covers an argument list longer than the kernel
// command line (2048 bytes) with more than 32 arguments.
func TestLinuxUrunitLongArgs(t *testing.T) {
	t.Parallel()

	cmdLine := []string{"/urunit", "/app"}
	for i := range 40 {
		cmdLine = append(cmdLine, strconv.Itoa(i)+strings.Repeat("x", 100))
	}
	l := &Linux{InitrdConf: true, RootFsType: "virtiofs"}
	require.NoError(t, l.parseCmdLine(cmdLine))
	conf := l.buildUrunitConfig()

	assert.Contains(t, conf, "\nARC:41\n")
	assert.Equal(t, 41, strings.Count(conf, "\nARV:"))
	assert.Contains(t, conf, "\nARV:"+cmdLine[41]+"\nUCE\n")

	cmd, err := l.CommandString()
	require.NoError(t, err)
	assert.True(t, strings.HasSuffix(cmd, " init=/urunit"), "unexpected command line: %s", cmd)
}

func TestLinuxCommandStringConsole(t *testing.T) {
	t.Parallel()

	for _, monitor := range []string{"qemu", "firecracker", "cloud-hypervisor"} {
		for _, rootfs := range []string{"initrd", "block", "virtiofs"} {
			t.Run(monitor+"/"+rootfs, func(t *testing.T) {
				t.Parallel()

				console := "console=ttyS0"
				if runtime.GOARCH == "arm64" {
					switch monitor {
					case "qemu":
						console = "console=ttyAMA0"
					case "cloud-hypervisor":
						console = "console=hvc0"
					}
				}
				l := &Linux{Monitor: monitor, RootFsType: rootfs, InitrdConf: true}
				require.NoError(t, l.parseCmdLine([]string{"/urunit", "/bin/echo", "hello world", "--flag"}))
				cmdline, err := l.CommandString()
				require.NoError(t, err)
				assert.Contains(t, strings.Fields(cmdline), console)
			})
		}
	}
}
