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
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urunc-dev/urunc/pkg/unikontainers/types"
)

func TestRumprunCommandString(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		params   types.UnikernelParams
		expected string
	}{
		{
			name:     "a single argument",
			params:   types.UnikernelParams{CmdLine: []string{"redis-server"}},
			expected: `{"rc_TESTING":[{"bin":"redis-server","argv":[]}]}`,
		},
		{
			name:     "an argument with a space stays one argument",
			params:   types.UnikernelParams{CmdLine: []string{"redis-server", "--password", "a b"}},
			expected: `{"rc_TESTING":[{"bin":"redis-server","argv":["--password","a b"]}]}`,
		},
		{
			name:     "an empty argument is kept",
			params:   types.UnikernelParams{CmdLine: []string{"redis-server", "--file", ""}},
			expected: `{"rc_TESTING":[{"bin":"redis-server","argv":["--file",""]}]}`,
		},
		{
			name:     "no arguments leaves the command line empty",
			params:   types.UnikernelParams{},
			expected: `{"cmdline":""}`,
		},
		{
			name: "the environment follows the command",
			params: types.UnikernelParams{
				CmdLine: []string{"app", "x y"},
				EnvVars: []string{"FOO=bar"},
			},
			expected: `{"rc_TESTING":[{"bin":"app","argv":["x y"]}],"env":"FOO=bar"}`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rumprun := newRumprun()
			require.NoError(t, rumprun.Init(tc.params))
			got, err := rumprun.CommandString()
			require.NoError(t, err)
			assert.Equal(t, tc.expected, got)
		})
	}
}
