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

// Package confinedfd opens and creates regular files through fds. A path in a
// rootfs can be a symlink, a device node or a FIFO, and a bind mount source
// can be any file of the host. OpenAt and OpenHostWithStat look the path up as
// an O_PATH fd, check the file type on the fd and open only a regular file,
// through the same fd. Create makes a new regular file and never opens an
// existing one.
//
// The origin of the path selects the function:
//   - A path inside a rootfs: open the rootfs once with OpenRoot. Then call
//     OpenAt for an existing file or Create for a new file. Every lookup stays
//     inside the rootfs.
//   - A host file to copy, such as a bind mount source: call
//     OpenHostWithStat. The file opens read-only, along with the stat that
//     the copy needs.
package confinedfd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	pathrs "github.com/cyphar/filepath-securejoin/pathrs-lite"
	"golang.org/x/sys/unix"
)

// ErrNotRegular reports a path that is not a regular file.
var ErrNotRegular = errors.New("not a regular file")

// OpenRoot opens the rootfs of a container as an O_PATH fd, for OpenAt and
// Create.
//
// Arguments:
//   - rootfs: the path of the rootfs. The caller trusts the path itself.
//
// Returns:
//   - an O_PATH fd of rootfs.
//   - an error when rootfs can not be opened or is not a directory.
func OpenRoot(rootfs string) (*os.File, error) {
	return os.OpenFile(rootfs, unix.O_PATH|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
}

// OpenAt opens a regular file inside the rootfs of a container. OpenAt checks
// the file type on an O_PATH fd, before the open. A check after the open comes
// too late: opening a device node runs its driver, and opening a FIFO blocks.
// The final open goes through the O_PATH fd, so it reaches the checked inode.
//
// Arguments:
//   - root: an O_PATH fd of the rootfs, as OpenRoot returns it.
//   - path: the file inside root. Symlinks resolve inside root.
//   - flags: the open(2) flags of the returned file. O_CLOEXEC is always set.
//
// Returns:
//   - the open file.
//   - an error when path can not be opened or is not a regular file. In the
//     second case the error wraps ErrNotRegular. The error wraps
//     os.ErrNotExist only when path does not exist.
func OpenAt(root *os.File, path string, flags int) (*os.File, error) {
	handle, err := pathrs.OpenatInRoot(root, path)
	if err != nil {
		return nil, err
	}
	defer handle.Close()

	f, _, err := fstatAndReopen(handle, path, flags)
	return f, err
}

// OpenHostWithStat opens a regular file of the host for reading, along with
// its stat. Every caller copies the file, and the copy needs the size, the
// mode, the owner and the modification time. The type check takes the stat
// anyway, so the caller needs no second fstat.
//
// The caller of the runtime picks the path, and the path may point anywhere
// on the host, so the path resolves as in os.Open. OpenHostWithStat checks the
// file type on an O_PATH fd, as OpenAt does.
//
// Arguments:
//   - path: the file on the host. A relative path starts at the working
//     directory.
//
// Returns:
//   - the file, open read-only with O_CLOEXEC.
//   - the stat of the file.
//   - an error when path can not be opened or is not a regular file. In the
//     second case the error wraps ErrNotRegular.
func OpenHostWithStat(path string) (*os.File, unix.Stat_t, error) {
	handle, err := os.OpenFile(path, unix.O_PATH|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, unix.Stat_t{}, err
	}
	defer handle.Close()

	return fstatAndReopen(handle, path, os.O_RDONLY)
}

// fstatAndReopen opens the file behind an O_PATH fd, if fstat reports a
// regular file.
//
// Arguments:
//   - handle: an O_PATH fd of the file.
//   - path: the path of the file, for the error message.
//   - flags: the open(2) flags of the returned file. O_CLOEXEC is always set.
//
// Returns:
//   - the open file, which is the inode of handle.
//   - the stat of the file, as the type check took it.
//   - an error when the stat or the open fails, or when the file is not a
//     regular file. In the last case the error wraps ErrNotRegular.
func fstatAndReopen(handle *os.File, path string, flags int) (*os.File, unix.Stat_t, error) {
	// unix.Fstat fills a stack variable, while handle.Stat allocates an
	// os.FileInfo on every open.
	var st unix.Stat_t
	err := unix.Fstat(int(handle.Fd()), &st)
	if err != nil {
		// A failed fstat on an open fd is a host problem, as a failed reopen
		// is below.
		return nil, unix.Stat_t{}, fmt.Errorf("failed to stat %s: %v", path, err)
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG {
		return nil, unix.Stat_t{}, fmt.Errorf("%s is %w", path, ErrNotRegular)
	}

	f, err := pathrs.Reopen(handle, flags)
	if err != nil {
		// A failed reopen is a host problem, such as a missing procfs. %v
		// drops the errno, so a caller never takes an ENOENT of procfs for
		// a missing path.
		return nil, unix.Stat_t{}, fmt.Errorf("failed to reopen %s: %v", path, err)
	}

	return f, st, nil
}

// Create creates a new regular file inside the rootfs of a container, along
// with its missing parent directories.
//
// Arguments:
//   - root: an O_PATH fd of the rootfs, as OpenRoot returns it.
//   - path: the file inside root, as a clean path whose last element is not
//     "/", "." or "..". Symlinks in the parent directories resolve inside
//     root.
//   - flags: the open(2) flags of the returned file, besides O_CREAT, O_EXCL,
//     O_NOFOLLOW and O_CLOEXEC, which are always set.
//   - mode: the permission bits of the new file, before the umask.
//
// Returns:
//   - the new file.
//   - an error that wraps os.ErrInvalid when path is not clean or names no
//     file.
//   - another error when a parent directory can not be created, or when path
//     already exists, even as a dangling symlink.
func Create(root *os.File, path string, flags int, mode uint32) (*os.File, error) {
	// A path that is not clean splits into the wrong parent and name. With a
	// trailing slash, the parent would become a directory of that name.
	name := filepath.Base(path)
	if path != filepath.Clean(path) || name == "/" || name == "." || name == ".." {
		return nil, fmt.Errorf("%w: %q is not a clean path to a file", os.ErrInvalid, path)
	}

	parent, err := pathrs.MkdirAllHandle(root, filepath.Dir(path), 0o755)
	if err != nil {
		return nil, err
	}
	defer parent.Close()

	// O_EXCL does not follow a symlink and fails on an existing path.
	fd, err := unix.Openat(int(parent.Fd()), name, unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC|flags, mode)
	if err != nil {
		return nil, err
	}

	return os.NewFile(uintptr(fd), path), nil
}
