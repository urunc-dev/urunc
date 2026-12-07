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

package confinedfd

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

// assertCloexec checks that f has FD_CLOEXEC, so that f does not survive the
// syscall.Exec of the monitor.
func assertCloexec(t *testing.T, f *os.File) {
	t.Helper()

	flags, err := unix.FcntlInt(f.Fd(), unix.F_GETFD, 0)
	require.NoError(t, err)
	assert.NotZero(t, flags&unix.FD_CLOEXEC)
}

// openAt opens path inside rootfs with OpenRoot and OpenAt, and returns what
// OpenAt returns.
func openAt(t *testing.T, rootfs string, path string, flags int) (*os.File, error) {
	t.Helper()

	root, err := OpenRoot(rootfs)
	require.NoError(t, err)
	defer root.Close()

	return OpenAt(root, path, flags)
}

func TestOpenAtRegularFile(t *testing.T) {
	t.Parallel()

	rootfs := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(rootfs, "boot"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(rootfs, "boot/kernel"), []byte("kernel"), 0o600))
	require.NoError(t, os.Symlink("/boot/kernel", filepath.Join(rootfs, "link")))

	for _, path := range []string{"boot/kernel", "/boot/kernel", "link"} {
		f, err := openAt(t, rootfs, path, os.O_RDONLY)
		require.NoError(t, err, path)
		assertCloexec(t, f)
		content, err := io.ReadAll(f)
		require.NoError(t, err)
		assert.Equal(t, "kernel", string(content), path)
		require.NoError(t, f.Close())
	}
}

// A FIFO must fail at once instead of blocking the open.
func TestOpenAtRefusesNonRegularFile(t *testing.T) {
	t.Parallel()

	rootfs := t.TempDir()
	require.NoError(t, unix.Mkfifo(filepath.Join(rootfs, "fifo"), 0o600))
	require.NoError(t, os.Mkdir(filepath.Join(rootfs, "dir"), 0o755))
	require.NoError(t, os.Symlink("fifo", filepath.Join(rootfs, "link")))

	for _, path := range []string{"fifo", "dir", "link"} {
		_, err := openAt(t, rootfs, path, os.O_RDONLY)
		assert.ErrorIs(t, err, ErrNotRegular, path)
	}
}

func TestOpenAtMissingFile(t *testing.T) {
	t.Parallel()

	_, err := openAt(t, t.TempDir(), "missing", os.O_RDONLY)
	assert.ErrorIs(t, err, os.ErrNotExist)
}

// A relative and an absolute symlink both resolve inside the rootfs, where
// the target does not exist.
func TestOpenAtStaysInsideRootfs(t *testing.T) {
	t.Parallel()

	outside := filepath.Join(t.TempDir(), "secret")
	require.NoError(t, os.WriteFile(outside, []byte("secret"), 0o600))
	rootfs := t.TempDir()
	relative, err := filepath.Rel(rootfs, outside)
	require.NoError(t, err)
	require.NoError(t, os.Symlink(relative, filepath.Join(rootfs, "relative")))
	require.NoError(t, os.Symlink(outside, filepath.Join(rootfs, "absolute")))

	for _, path := range []string{"relative", "absolute", relative} {
		_, err := openAt(t, rootfs, path, os.O_RDONLY)
		assert.ErrorIs(t, err, os.ErrNotExist, path)
	}
}

// Opening a device node runs its driver, so the type check must come before
// the open. Only root can create a device node.
func TestOpenAtRefusesDeviceNodeAsRoot(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("needs root, see make unittest_root")
	}

	rootfs := t.TempDir()
	// The character device 1:3 is /dev/null.
	require.NoError(t, unix.Mknod(filepath.Join(rootfs, "null"), unix.S_IFCHR|0o666, int(unix.Mkdev(1, 3)))) //#nosec G115 -- constant device number

	_, err := openAt(t, rootfs, "null", os.O_WRONLY)
	assert.ErrorIs(t, err, ErrNotRegular)
}

func TestCreateFile(t *testing.T) {
	t.Parallel()

	rootfs := t.TempDir()
	root, err := OpenRoot(rootfs)
	require.NoError(t, err)
	defer root.Close()

	f, err := Create(root, "/etc/new/file", os.O_WRONLY, 0o600)
	require.NoError(t, err)
	assertCloexec(t, f)
	_, err = f.WriteString("data")
	require.NoError(t, err)
	require.NoError(t, f.Close())

	content, err := os.ReadFile(filepath.Join(rootfs, "etc/new/file"))
	require.NoError(t, err)
	assert.Equal(t, "data", string(content))
}

// A path that is not clean, or whose last element names no file, fails before
// anything is created. A trailing slash would otherwise turn the parent into a
// directory of the same name.
func TestCreateRefusesUncleanPath(t *testing.T) {
	t.Parallel()

	rootfs := t.TempDir()
	root, err := OpenRoot(rootfs)
	require.NoError(t, err)
	defer root.Close()

	for _, path := range []string{"a/b/", "a//b", "a/./b", "a/../b", "/a/..", "", ".", "..", "/"} {
		_, err := Create(root, path, os.O_WRONLY, 0o644)
		assert.ErrorIs(t, err, os.ErrInvalid, "%q", path)
	}
	entries, err := os.ReadDir(rootfs)
	require.NoError(t, err)
	assert.Empty(t, entries)
}

// Create never opens an existing path, and creates nothing through a dangling
// symlink.
func TestCreateRefusesExistingPath(t *testing.T) {
	t.Parallel()

	outside := filepath.Join(t.TempDir(), "created")
	rootfs := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(rootfs, "file"), []byte("old"), 0o600))
	require.NoError(t, os.Symlink(outside, filepath.Join(rootfs, "dangling")))
	root, err := OpenRoot(rootfs)
	require.NoError(t, err)
	defer root.Close()

	for _, path := range []string{"file", "dangling"} {
		_, err := Create(root, path, os.O_WRONLY, 0o600)
		assert.ErrorIs(t, err, os.ErrExist, path)
	}
	assert.NoFileExists(t, outside)
	content, err := os.ReadFile(filepath.Join(rootfs, "file"))
	require.NoError(t, err)
	assert.Equal(t, "old", string(content))
}

// A symlink in the parent directories resolves inside the rootfs.
func TestCreateParentStaysInsideRootfs(t *testing.T) {
	t.Parallel()

	outside := t.TempDir()
	rootfs := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(rootfs, outside), 0o755))
	require.NoError(t, os.Symlink(outside, filepath.Join(rootfs, "dir")))
	root, err := OpenRoot(rootfs)
	require.NoError(t, err)
	defer root.Close()

	f, err := Create(root, "dir/file", os.O_WRONLY, 0o600)
	require.NoError(t, err)
	require.NoError(t, f.Close())

	assert.NoFileExists(t, filepath.Join(outside, "file"))
	assert.FileExists(t, filepath.Join(rootfs, outside, "file"))
}

// The caller of the runtime picks the path of OpenHostWithStat, so a symlink
// resolves as in os.Open. The file opens read-only, and the stat describes
// the target of the symlink.
func TestOpenHostWithStatRegularFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	require.NoError(t, os.WriteFile(file, []byte("data"), 0o600))
	require.NoError(t, os.Chmod(file, 0o640))
	link := filepath.Join(dir, "link")
	require.NoError(t, os.Symlink(file, link))

	for _, path := range []string{file, link} {
		f, st, err := OpenHostWithStat(path)
		require.NoError(t, err, path)
		assertCloexec(t, f)
		assert.Equal(t, uint32(unix.S_IFREG|0o640), st.Mode, path)
		assert.Equal(t, int64(len("data")), st.Size, path)
		assert.Equal(t, os.Getuid(), int(st.Uid), path)
		_, err = f.Write([]byte("x"))
		assert.Error(t, err, path)
		content, err := io.ReadAll(f)
		require.NoError(t, err)
		assert.Equal(t, "data", string(content), path)
		require.NoError(t, f.Close())
	}
}

// A relative path starts at the working directory, as in os.Open.
func TestOpenHostWithStatRelativePath(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "file"), []byte("data"), 0o600))
	t.Chdir(dir)

	f, _, err := OpenHostWithStat("file")
	require.NoError(t, err)
	content, err := io.ReadAll(f)
	require.NoError(t, err)
	assert.Equal(t, "data", string(content))
	require.NoError(t, f.Close())
}

// A FIFO or a device node fails before the open. Every host has the device
// node /dev/null, so the test needs no root.
func TestOpenHostWithStatRefusesNonRegularFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	fifo := filepath.Join(dir, "fifo")
	require.NoError(t, unix.Mkfifo(fifo, 0o600))
	link := filepath.Join(dir, "link")
	require.NoError(t, os.Symlink(fifo, link))

	for _, path := range []string{fifo, link, dir, "/dev/null"} {
		_, _, err := OpenHostWithStat(path)
		assert.ErrorIs(t, err, ErrNotRegular, path)
	}
	_, _, err := OpenHostWithStat(filepath.Join(dir, "missing"))
	assert.ErrorIs(t, err, os.ErrNotExist)
}
