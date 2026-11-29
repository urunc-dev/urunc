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
