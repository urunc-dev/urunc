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

package unikontainers

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/opencontainers/runtime-spec/specs-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"

	"github.com/urunc-dev/urunc/pkg/network/localdns"
)

// Only ENOENT gets the hint, which keeps the error for errors.Is.
func TestHintHostLibs(t *testing.T) {
	t.Parallel()

	err := hintHostLibs(fmt.Errorf("failed to execute /usr/bin/qemu-system-x86_64: %w", unix.ENOENT))
	assert.ErrorIs(t, err, unix.ENOENT)
	assert.ErrorContains(t, err, "needs its libraries in host_libs")

	err = hintHostLibs(fmt.Errorf("failed to execute /usr/bin/qemu-system-x86_64: %w", unix.EACCES))
	assert.EqualError(t, err, "failed to execute /usr/bin/qemu-system-x86_64: permission denied")
}

// The binary exists, but its interpreter does not, as for a dynamically linked
// binary without its libraries. The test is not parallel, since a fork of
// another test could keep the binary open for writing and make the exec fail
// with ETXTBSY.
func TestSpawnProcessMissingInterpreter(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "virtiofsd")
	err := os.WriteFile(bin, []byte("#!/nonexistent/ld.so\n"), 0o600)
	require.NoError(t, err)
	err = os.Chmod(bin, 0o700)
	require.NoError(t, err)

	err = spawnProcess([]string{bin})
	assert.ErrorIs(t, err, unix.ENOENT)
	assert.ErrorContains(t, err, "needs its libraries in host_libs")
}

func TestWritePidFile(t *testing.T) {
	tmpDir := t.TempDir() // Create a temporary directory for the test
	pidFilePath := filepath.Join(tmpDir, "test.pid")
	pid := 12345

	// Call the function
	err := writePidFile(pidFilePath, pid)
	assert.NoError(t, err, "Expected no error in writing PID file")

	// Check if the PID file exists
	_, err = os.Stat(pidFilePath)
	assert.NoError(t, err, "Expected PID file to exist")

	// Check if the content of the PID file is correct
	content, err := os.ReadFile(pidFilePath)
	assert.NoError(t, err, "Expected no error in reading PID file")
	assert.Equal(t, strconv.Itoa(pid), string(content), "Expected PID file content to be %d", pid)

	// Clean up
	os.Remove(pidFilePath)
}

func TestCopyFile(t *testing.T) {
	t.Run("copy file success", func(t *testing.T) {
		t.Parallel()
		// Create a temporary source file
		tmpDir := t.TempDir()
		srcFile, err := os.CreateTemp(tmpDir, "src*.txt")

		assert.NoError(t, err)

		// Write some content to the source file
		content := "Hello, world!"
		_, err = srcFile.WriteString(content)
		assert.NoError(t, err)
		srcFile.Close()

		// Create a temporary target directory
		targetDir := t.TempDir()
		_, filename := filepath.Split(srcFile.Name())
		copiedFilePath := filepath.Join(targetDir, filename)

		// Call the function
		err = copyFile(srcFile.Name(), copiedFilePath)
		assert.NoError(t, err, "Expected no error in copying file")

		// Verify the file was copied
		copiedContent, err := os.ReadFile(copiedFilePath)
		assert.NoError(t, err, "Expected no error in reading copied file")
		assert.Equal(t, content, string(copiedContent), "Expected copied content to match original")
	})

	t.Run("copy file no source found", func(t *testing.T) {
		t.Parallel()
		// Create a temporary target directory
		targetDir := t.TempDir()

		// Call the function with a non-existent source file
		err := copyFile("nonexistent.txt", targetDir)
		assert.Error(t, err, "Expected an error for non-existent source file")
	})

	t.Run("copy file target dir creation failed", func(t *testing.T) {
		t.Parallel()
		// Create a temporary source file
		tmpDir := t.TempDir()
		srcFile, err := os.CreateTemp(tmpDir, "src*.txt")
		assert.NoError(t, err)

		// Write some content to the source file
		content := "Hello, world!"
		_, err = srcFile.WriteString(content)
		assert.NoError(t, err)
		srcFile.Close()

		// Use a target directory path that cannot be created
		targetDir := filepath.Join(string(filepath.Separator), "invalid", "path")

		// Call the function
		err = copyFile(srcFile.Name(), targetDir)
		assert.Error(t, err, "Expected an error for invalid target directory path")
	})

	t.Run("copy file target file creation failed", func(t *testing.T) {
		t.Parallel()
		// Create a temporary source file
		tmpDir := t.TempDir()
		srcFile, err := os.CreateTemp(tmpDir, "src*.txt")
		assert.NoError(t, err)

		// Write some content to the source file
		content := "Hello, world!"
		_, err = srcFile.WriteString(content)
		assert.NoError(t, err)
		srcFile.Close()

		// Create a temporary target directory and a read-only file with the same name as the source file
		targetDir := t.TempDir()
		_, filename := filepath.Split(srcFile.Name())
		targetFilePath := filepath.Join(targetDir, filename)
		targetFile, err := os.OpenFile(targetFilePath, os.O_RDONLY|os.O_CREATE, 0444)
		assert.NoError(t, err)
		targetFile.Close()

		// Call the function
		err = copyFile(srcFile.Name(), targetFilePath)
		assert.Error(t, err, "Expected an error for read-only target file")
	})
}

func TestMoveFile(t *testing.T) {
	t.Run("move file success", func(t *testing.T) {
		t.Parallel()
		// Create a temporary source file
		tmpDir := t.TempDir()
		srcFile, err := os.CreateTemp(tmpDir, "src*.txt")
		assert.NoError(t, err)

		// Write some content to the source file
		content := "Hello, world!"
		_, err = srcFile.WriteString(content)
		assert.NoError(t, err)
		srcFile.Close()

		// Create a temporary target directory
		targetDir := t.TempDir()
		_, filename := filepath.Split(srcFile.Name())
		movedFilePath := filepath.Join(targetDir, filename)

		// Call the function
		err = moveFile(srcFile.Name(), movedFilePath)
		assert.NoError(t, err, "Expected no error in moving file")

		// Verify the file was moved
		movedContent, err := os.ReadFile(movedFilePath)
		assert.NoError(t, err, "Expected no error in reading moved file")
		assert.Equal(t, content, string(movedContent), "Expected moved content to match original")

		// Verify the source file was removed
		_, err = os.Stat(srcFile.Name())
		assert.True(t, os.IsNotExist(err), "Expected source file to be removed")
	})

	t.Run("move file source not found", func(t *testing.T) {
		t.Parallel()
		// Create a temporary target directory
		targetDir := t.TempDir()

		// Call the function with a non-existent source file
		err := moveFile("nonexistent.txt", filepath.Join(targetDir, "out.txt"))
		assert.Error(t, err, "Expected an error for non-existent source file")
	})

	t.Run("move file target dir creation failed", func(t *testing.T) {
		t.Parallel()
		// Create a temporary source file
		tmpDir := t.TempDir()
		srcFile, err := os.CreateTemp(tmpDir, "src*.txt")
		assert.NoError(t, err)

		// Write some content to the source file
		content := "Hello, world!"
		_, err = srcFile.WriteString(content)
		assert.NoError(t, err)
		srcFile.Close()

		// Use a target path whose parent directory cannot be created
		targetPath := filepath.Join(string(filepath.Separator), "invalid", "path", "file.txt")

		// Call the function
		err = moveFile(srcFile.Name(), targetPath)
		assert.Error(t, err, "Expected an error for invalid target directory path")

		// Verify the source file still exists
		_, err = os.Stat(srcFile.Name())
		assert.False(t, os.IsNotExist(err), "Expected source file to still exist")
	})

	t.Run("move file target file creation failed", func(t *testing.T) {
		t.Parallel()
		// Create a temporary source file
		tmpDir := t.TempDir()
		srcFile, err := os.CreateTemp(tmpDir, "src*.txt")
		assert.NoError(t, err)

		// Write some content to the source file
		content := "Hello, world!"
		_, err = srcFile.WriteString(content)
		assert.NoError(t, err)
		srcFile.Close()

		// Create a temporary target directory and a read-only file with the same name as the source file
		targetDir := t.TempDir()
		_, filename := filepath.Split(srcFile.Name())
		targetFilePath := filepath.Join(targetDir, filename)
		targetFile, err := os.OpenFile(targetFilePath, os.O_RDONLY|os.O_CREATE, 0444)
		assert.NoError(t, err)
		targetFile.Close()

		// Call the function
		err = moveFile(srcFile.Name(), targetFilePath)
		assert.Error(t, err, "Expected an error for read-only target file")

		// Verify the source file still exists
		_, err = os.Stat(srcFile.Name())
		assert.False(t, os.IsNotExist(err), "Expected source file to still exist")
	})
}

func TestRemovePreservesOrder(t *testing.T) {
	t.Parallel()
	result := remove([]string{"a", "b", "c", "d"}, 0)
	assert.Equal(t, []string{"b", "c", "d"}, result)
}

// TestFindNS checks that findNS lets callers tell apart a namespace type
// missing from the spec from one that's present but not created yet
// (empty path). Exec() relies on that distinction to decide when it's
// safe to pivot_root.
func TestFindNS(t *testing.T) {
	t.Parallel()

	t.Run("namespace type missing from spec", func(t *testing.T) {
		t.Parallel()
		namespaces := []specs.LinuxNamespace{
			{Type: specs.NetworkNamespace, Path: "/dummy/path"},
		}
		path, err := findNS(namespaces, specs.MountNamespace)
		assert.Empty(t, path)
		assert.Error(t, err)
		assert.False(t, errors.Is(err, ErrNotExistingNS), "a namespace type absent from the spec must not be reported as ErrNotExistingNS")
	})

	t.Run("namespace present without a path yet", func(t *testing.T) {
		t.Parallel()
		namespaces := []specs.LinuxNamespace{
			{Type: specs.MountNamespace, Path: ""},
		}
		path, err := findNS(namespaces, specs.MountNamespace)
		assert.Empty(t, path)
		assert.ErrorIs(t, err, ErrNotExistingNS)
	})

	t.Run("namespace present with an existing path", func(t *testing.T) {
		t.Parallel()
		nsPath := t.TempDir()

		namespaces := []specs.LinuxNamespace{
			{Type: specs.MountNamespace, Path: nsPath},
		}
		path, err := findNS(namespaces, specs.MountNamespace)
		assert.NoError(t, err)
		assert.Equal(t, nsPath, path)
	})
}

func TestLoadSpec(t *testing.T) {
	t.Run("load spec success", func(t *testing.T) {
		t.Parallel()
		// Create a temporary directory
		tempDir := t.TempDir()

		// Create a valid config.json file
		spec := specs.Spec{
			Version: "1.0.0",
		}
		configData, err := json.Marshal(spec)
		assert.NoError(t, err)

		configPath := filepath.Join(tempDir, configFilename)
		err = os.WriteFile(configPath, configData, 0600)
		assert.NoError(t, err)

		// Call the function
		loadedSpec, err := loadSpec(tempDir)
		assert.NoError(t, err, "Expected no error in loading spec")
		assert.Equal(t, spec, *loadedSpec, "Expected loaded spec to match original")
	})

	t.Run("load spec invalid bundle path", func(t *testing.T) {
		t.Parallel()
		// Call the function with an invalid bundle path
		_, err := loadSpec("invalid/path")
		assert.Error(t, err, "Expected an error for invalid bundle path")
		assert.Contains(t, err.Error(), "no such file or directory", "Expected specific error message")
	})

	t.Run("load spec config file not found", func(t *testing.T) {
		t.Parallel()
		// Create a temporary directory
		tempDir := t.TempDir()

		// Call the function with a valid bundle path but without config.json
		_, err := loadSpec(tempDir)
		assert.Error(t, err, "Expected an error for missing "+configFilename+" file")
		assert.Contains(t, err.Error(), "failed to read specification file", "Expected specific error message")
	})

	t.Run("load spec invalid config file", func(t *testing.T) {
		t.Parallel()
		// Create a temporary directory
		tempDir := t.TempDir()

		// Create an invalid config.json file
		configPath := filepath.Join(tempDir, configFilename)
		err := os.WriteFile(configPath, []byte("invalid json"), 0600)
		assert.NoError(t, err)

		// Call the function
		_, err = loadSpec(tempDir)
		assert.Error(t, err, "Expected an error for invalid "+configFilename+" file")
		assert.Contains(t, err.Error(), "failed to parse specification json", "Expected specific error message")
	})
}

func TestGuestDNS(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		expected string
	}{
		{
			name:     "single nameserver",
			content:  "nameserver 10.96.0.10\n",
			expected: "10.96.0.10",
		},
		{
			name:     "first nameserver is used",
			content:  "search svc.cluster.local\nnameserver 10.96.0.10\nnameserver 8.8.4.4\noptions ndots:5\n",
			expected: "10.96.0.10",
		},
		{
			name:     "comments are ignored",
			content:  "# nameserver 1.1.1.1\n\n   nameserver\t192.168.1.1  \n",
			expected: "192.168.1.1",
		},
		{
			name:     "loopback nameserver is skipped",
			content:  "nameserver 127.0.0.11\nnameserver 1.1.1.1\n",
			expected: "1.1.1.1",
		},
		{
			name:     "IPv6 nameserver is skipped",
			content:  "nameserver fd00::1\nnameserver 1.1.1.1\n",
			expected: "1.1.1.1",
		},
		{
			name:     "invalid entries are skipped",
			content:  "nameserver\nnameserver not-an-ip\nnameserver 1.1.1.1\n", //nolint:dupword
			expected: "1.1.1.1",
		},
		{
			name:     "no usable nameserver",
			content:  "search svc.cluster.local\nnameserver 127.0.0.53\n",
			expected: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			resolvConf := filepath.Join(t.TempDir(), "resolv.conf")
			err := os.WriteFile(resolvConf, []byte(tc.content), 0600)
			assert.NoError(t, err)
			mounts := []specs.Mount{
				{Destination: "/etc/hostname", Source: "/dummy/hostname"},
				{Destination: "/etc/resolv.conf", Source: resolvConf},
			}

			server, fwd := guestDNS(mounts, testGuestDNSIP, false)
			assert.Equal(t, tc.expected, server)
			assert.Nil(t, fwd)
		})
	}

	t.Run("no resolv.conf mount", func(t *testing.T) {
		t.Parallel()
		mounts := []specs.Mount{
			{Destination: "/etc/hostname", Source: "/dummy/hostname"},
		}

		server, fwd := guestDNS(mounts, testGuestDNSIP, true)
		assert.Equal(t, "", server)
		assert.Nil(t, fwd)
	})

	t.Run("missing resolv.conf file", func(t *testing.T) {
		t.Parallel()
		mounts := []specs.Mount{
			{Destination: "/etc/resolv.conf", Source: filepath.Join(t.TempDir(), "resolv.conf")},
		}

		server, fwd := guestDNS(mounts, testGuestDNSIP, true)
		assert.Equal(t, "", server)
		assert.Nil(t, fwd)
	})

	t.Run("loopback nameserver is forwarded", func(t *testing.T) {
		t.Parallel()
		resolvConf := filepath.Join(t.TempDir(), "resolv.conf")
		err := os.WriteFile(resolvConf, []byte("nameserver 127.0.0.11\noptions ndots:0\n"), 0600)
		assert.NoError(t, err)
		mounts := []specs.Mount{{Destination: "/etc/resolv.conf", Source: resolvConf}}

		server, fwd := guestDNS(mounts, testGuestDNSIP, true)
		assert.Equal(t, testGuestDNSIP, server)
		assert.Equal(t, &localdns.Config{GuestIP: testGuestDNSIP, Upstream: "127.0.0.11"}, fwd)
	})
}

const testGuestDNSIP = "192.168.100.100"

// OCI mounts apply in order, so the last /etc/resolv.conf mount is the file
// the container sees.
func TestResolvConfMount(t *testing.T) {
	t.Parallel()
	mounts := []specs.Mount{
		{Destination: "/etc/resolv.conf", Source: "/engine/resolv.conf"},
		{Destination: "/etc/hosts", Source: "/engine/hosts"},
		{Destination: "/etc/resolv.conf/", Source: "/user/resolv.conf"},
	}
	m, ok := resolvConfMount(mounts)
	assert.True(t, ok)
	assert.Equal(t, "/user/resolv.conf", m.Source)
	_, ok = resolvConfMount(mounts[1:2])
	assert.False(t, ok)
}
