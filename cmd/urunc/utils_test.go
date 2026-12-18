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
	"context"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"
)

func TestValidateID(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		id          string
		expectedErr error
	}{
		{name: "lowercase letters", id: "abc"},
		{name: "all allowed characters", id: "Az09_+-."},
		{name: "dots inside the ID", id: "a.b..c"},
		{name: "three dots", id: "..."},
		{name: "empty", id: "", expectedErr: ErrEmptyContainerID},
		{name: "slash", id: "a/b", expectedErr: ErrInvalidID},
		{name: "space", id: "a b", expectedErr: ErrInvalidID},
		{name: "colon", id: "a:b", expectedErr: ErrInvalidID},
		{name: "non-ASCII letter", id: "café", expectedErr: ErrInvalidID},
		{name: "null byte", id: "a\x00b", expectedErr: ErrInvalidID},
		{name: "current directory", id: ".", expectedErr: ErrInvalidID},
		{name: "parent directory", id: "..", expectedErr: ErrInvalidID},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := validateID(tc.id)
			if tc.expectedErr == nil {
				assert.NoError(t, err)
				return
			}
			assert.ErrorIs(t, err, tc.expectedErr)
		})
	}
}

func TestCheckArgs(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		args      []string
		expected  int
		checkType int
		errMsg    string
	}{
		{name: "exact with the expected number", args: []string{"c1"}, expected: 1, checkType: exactArgs},
		{name: "exact with fewer", args: []string{}, expected: 1, checkType: exactArgs, errMsg: `"test" requires exactly 1 argument(s)`},
		{name: "exact with more", args: []string{"c1", "c2"}, expected: 1, checkType: exactArgs, errMsg: `"test" requires exactly 1 argument(s)`},
		{name: "min with the minimum number", args: []string{"c1"}, expected: 1, checkType: minArgs},
		{name: "min with more", args: []string{"c1", "KILL"}, expected: 1, checkType: minArgs},
		{name: "min with fewer", args: []string{}, expected: 1, checkType: minArgs, errMsg: `"test" requires a minimum of 1 argument(s)`},
		{name: "max with the maximum number", args: []string{"c1", "KILL"}, expected: 2, checkType: maxArgs},
		{name: "max with fewer", args: []string{}, expected: 2, checkType: maxArgs},
		{name: "max with more", args: []string{"c1", "KILL", "extra"}, expected: 2, checkType: maxArgs, errMsg: `"test" requires a maximum of 2 argument(s)`},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var checkErr error
			cmd := &cli.Command{
				Name:      "test",
				Writer:    io.Discard,
				ErrWriter: io.Discard,
				Action: func(_ context.Context, cmd *cli.Command) error {
					checkErr = checkArgs(cmd, tc.expected, tc.checkType)
					return nil
				},
			}
			require.NoError(t, cmd.Run(context.Background(), append([]string{"urunc"}, tc.args...)))

			if tc.errMsg == "" {
				assert.NoError(t, checkErr)
				return
			}
			assert.ErrorContains(t, checkErr, tc.errMsg)
		})
	}
}
