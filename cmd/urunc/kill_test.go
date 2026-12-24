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

package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

func TestParseSignal(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		input    string
		expected unix.Signal
	}{
		{name: "number", input: "9", expected: unix.SIGKILL},
		{name: "name with SIG prefix", input: "SIGTERM", expected: unix.SIGTERM},
		{name: "name without SIG prefix", input: "KILL", expected: unix.SIGKILL},
		{name: "lowercase name with SIG prefix", input: "sigusr1", expected: unix.SIGUSR1},
		{name: "lowercase name without SIG prefix", input: "hup", expected: unix.SIGHUP},
		{name: "mixed case name", input: "SigInt", expected: unix.SIGINT},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			signal, err := parseSignal(tc.input)
			require.NoError(t, err)
			assert.Equal(t, tc.expected, signal)
		})
	}
}

func TestParseSignalInvalid(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name  string
		input string
	}{
		{name: "empty", input: ""},
		{name: "only the SIG prefix", input: "SIG"},
		{name: "unknown name", input: "INVALID"},
		{name: "unknown name with SIG prefix", input: "SIG_INVALID"},
		{name: "number followed by letters", input: "9x"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			signal, err := parseSignal(tc.input)
			require.Error(t, err)
			assert.ErrorContains(t, err, "unknown signal")
			assert.Equal(t, unix.Signal(-1), signal)
		})
	}
}
