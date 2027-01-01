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
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func createDummyStateFile(t *testing.T, rootDir string, containerID string) {
	t.Helper()
	dir := filepath.Join(rootDir, containerID)
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, stateFileName), []byte(`{}`), 0o600))
}

func TestShouldFallbackToRunc(t *testing.T) {
	t.Parallel()

	t.Run("falls back when state exists in runc default XDG root", func(t *testing.T) {
		t.Parallel()
		xdgDir := t.TempDir()
		uruncRoot := filepath.Join(xdgDir, "urunc")
		runcRoot := filepath.Join(xdgDir, "runc")
		createDummyStateFile(t, runcRoot, "ctr1")

		assert.True(t, shouldFallbackToRunc(uruncRoot, "ctr1", xdgDir, true))
	})

	t.Run("does not fall back when container does not exist in runc root", func(t *testing.T) {
		t.Parallel()
		xdgDir := t.TempDir()
		uruncRoot := filepath.Join(xdgDir, "urunc")

		assert.False(t, shouldFallbackToRunc(uruncRoot, "missing", xdgDir, true))
	})

	t.Run("does not fall back when custom root is used", func(t *testing.T) {
		t.Parallel()
		xdgDir := t.TempDir()
		customRoot := t.TempDir()
		runcRoot := filepath.Join(xdgDir, "runc")
		createDummyStateFile(t, runcRoot, "ctr1")

		assert.False(t, shouldFallbackToRunc(customRoot, "ctr1", xdgDir, true))
	})

	t.Run("does not fall back when urunc already has state for container", func(t *testing.T) {
		t.Parallel()
		xdgDir := t.TempDir()
		uruncRoot := filepath.Join(xdgDir, "urunc")
		runcRoot := filepath.Join(xdgDir, "runc")
		createDummyStateFile(t, uruncRoot, "ctr1")
		createDummyStateFile(t, runcRoot, "ctr1")

		assert.False(t, shouldFallbackToRunc(uruncRoot, "ctr1", xdgDir, true))
	})

	t.Run("does not fall back when XDG is not honored and custom root differs from /run/urunc", func(t *testing.T) {
		t.Parallel()
		xdgDir := t.TempDir()
		uruncRoot := filepath.Join(xdgDir, "urunc")
		runcRoot := filepath.Join(xdgDir, "runc")
		createDummyStateFile(t, runcRoot, "ctr1")

		assert.False(t, shouldFallbackToRunc(uruncRoot, "ctr1", xdgDir, false))
	})
}

func TestDefaultRuntimeRoot(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "/run/urunc", defaultRuntimeRoot("urunc", "", false))
	assert.Equal(t, "/run/runc", defaultRuntimeRoot("runc", "", false))
	assert.Equal(t, "/run/urunc", defaultRuntimeRoot("urunc", "/run/user/1000", false))
	assert.Equal(t, "/run/runc", defaultRuntimeRoot("runc", "/run/user/1000", false))
	assert.Equal(t, filepath.Join("/run/user/1000", "urunc"), defaultRuntimeRoot("urunc", "/run/user/1000", true))
	assert.Equal(t, filepath.Join("/run/user/1000", "runc"), defaultRuntimeRoot("runc", "/run/user/1000", true))
}
