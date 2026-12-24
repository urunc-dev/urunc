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
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"
)

func TestReviseRootDir(t *testing.T) {
	t.Parallel()

	wd, err := os.Getwd()
	require.NoError(t, err)
	// Enough ".." elements to climb from the working directory up to "/".
	toFsRoot := strings.Repeat("../", strings.Count(wd, string(os.PathSeparator)))

	testCases := []struct {
		name     string
		args     []string
		expected string
		errMsg   string
	}{
		{name: "not set keeps the default", args: []string{}, expected: "/run/urunc"},
		{name: "absolute path", args: []string{"--root", "/tmp/urunc-state"}, expected: "/tmp/urunc-state"},
		{name: "absolute path is cleaned", args: []string{"--root", "/tmp//urunc/../urunc-state/"}, expected: "/tmp/urunc-state"},
		{name: "relative path becomes absolute", args: []string{"--root", "urunc-state"}, expected: filepath.Join(wd, "urunc-state")},
		{name: "filesystem root", args: []string{"--root", "/"}, errMsg: "should not be set to /"},
		{name: "relative path to the filesystem root", args: []string{"--root", toFsRoot}, errMsg: "should not be set to /"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var reviseErr error
			var root string
			cmd := &cli.Command{
				Name: "urunc",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "root", Value: "/run/urunc"},
				},
				Action: func(_ context.Context, cmd *cli.Command) error {
					reviseErr = reviseRootDir(cmd)
					root = cmd.String("root")
					return nil
				},
			}
			require.NoError(t, cmd.Run(context.Background(), append([]string{"urunc"}, tc.args...)))

			if tc.errMsg != "" {
				assert.ErrorContains(t, reviseErr, tc.errMsg)
				return
			}
			require.NoError(t, reviseErr)
			assert.Equal(t, tc.expected, root)
		})
	}
}
