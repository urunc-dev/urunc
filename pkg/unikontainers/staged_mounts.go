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
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	pathrs "github.com/cyphar/filepath-securejoin/pathrs-lite"
	"github.com/opencontainers/runtime-spec/specs-go"
	"golang.org/x/sys/unix"
)

// PlaceMountsArgv is argv[1] of the hook that places the staged mounts.
// libcontainer runs the hook after its mounts, before the pivot.
const PlaceMountsArgv = "place-mounts"

// mountStagingPath is the staging tmpfs in the monitor rootfs. With nesting,
// every bind mount of the container is mounted there first. The path to the
// tmpfs crosses only directories of urunc.
const mountStagingPath = "/.urunc_staged"

// StagedMount describes a bind mount on the staging tmpfs.
type StagedMount struct {
	// Destination is the destination inside the container's rootfs.
	Destination string `json:"destination"`
	// Propagation holds the propagation options of the mount, in the order
	// of the spec. The staged mount does not get them. A move under a
	// shared mount makes the moved mount shared, and an unbindable mount
	// can not move there at all. placeStagedMounts therefore applies the
	// options after the move, as a mount at the destination gets them.
	Propagation []string `json:"propagation,omitempty"`
}

// stagedMountPath returns the staging path of a bind mount.
//
// Arguments:
//   - i: the index of the bind mount, in the order of the spec.
//
// Returns:
//   - the path of the bind mount under mountStagingPath.
func stagedMountPath(i int) string {
	return filepath.Join(mountStagingPath, strconv.Itoa(i))
}

// splitPropagation separates the propagation options of a mount from its
// other options.
//
// Arguments:
//   - options: the options of the mount.
//
// Returns:
//   - the options that are not propagation options, in order.
//   - the propagation options, in order.
func splitPropagation(options []string) ([]string, []string) {
	var rest, propagation []string
	for _, o := range options {
		_, err := mapRootfsPropagationFlag(o)
		if err == nil {
			propagation = append(propagation, o)
			continue
		}
		rest = append(rest, o)
	}

	return rest, propagation
}

// stageBindMounts mounts each bind mount on the staging tmpfs instead of its
// destination. The staging tmpfs comes first, since the bind mounts are
// mounted inside the tmpfs. A staged mount has no propagation options. The
// options go to the StagedMount of the bind mount.
//
// Arguments:
//   - binds: the bind mounts of the container, as rebaseBindMounts returns
//     them.
//
// Returns:
//   - the staging tmpfs, followed by the bind mounts at their staging paths,
//     in order.
//   - the destination inside the container's rootfs and the propagation
//     options of each bind mount, in order.
func stageBindMounts(binds []specs.Mount) ([]specs.Mount, []StagedMount) {
	staged := make([]specs.Mount, 0, len(binds)+1)
	// move_mount can not take a mount out of a shared parent. An unbindable
	// mount is not shared. A recursive bind of a directory that holds the
	// monitor rootfs also skips an unbindable mount. A copy of the tmpfs
	// would keep the staging directory busy after the unmount.
	staged = append(staged, specs.Mount{
		Type:        "tmpfs",
		Source:      "tmpfs",
		Destination: mountStagingPath,
		Options:     []string{"nosuid", "nodev", "noexec", "mode=0700", "size=64k", "unbindable"},
	})
	placements := make([]StagedMount, 0, len(binds))
	for i, m := range binds {
		options, propagation := splitPropagation(m.Options)
		placements = append(placements, StagedMount{
			Destination: strings.TrimPrefix(m.Destination, containerRootfsMountPath),
			Propagation: propagation,
		})
		m.Destination = stagedMountPath(i)
		m.Options = options
		staged = append(staged, m)
	}

	return staged, placements
}

// placeMountsArgs builds the arguments of the place-mounts hook that follow
// PlaceMountsArgv. Each staged mount takes two arguments: its propagation
// options, joined with commas, and its destination.
//
// Arguments:
//   - monRootfs: the absolute path of the monitor rootfs.
//   - mounts: the staged mounts, in order.
//
// Returns:
//   - the arguments, which parsePlaceMountsArgs reads back.
func placeMountsArgs(monRootfs string, mounts []StagedMount) []string {
	args := make([]string, 0, 1+2*len(mounts))
	args = append(args, monRootfs)
	for _, m := range mounts {
		args = append(args, strings.Join(m.Propagation, ","), m.Destination)
	}

	return args
}

// parsePlaceMountsArgs reads the arguments that placeMountsArgs builds.
//
// Arguments:
//   - args: the arguments of the place-mounts hook after PlaceMountsArgv.
//
// Returns:
//   - the path of the monitor rootfs.
//   - the staged mounts, in order.
//   - an error when args holds no staged mount, or when a staged mount lacks
//     one of its two arguments.
func parsePlaceMountsArgs(args []string) (string, []StagedMount, error) {
	if len(args) < 3 || len(args)%2 == 0 {
		return "", nil, fmt.Errorf("%s needs the monitor rootfs and two arguments per mount, got %d arguments", PlaceMountsArgv, len(args))
	}
	// The loop condition keeps every pair inside pairs. The loop would skip a
	// trailing argument without its pair, so the check above rejects one.
	pairs := args[1:]
	mounts := make([]StagedMount, 0, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		var propagation []string
		if pairs[i] != "" {
			propagation = strings.Split(pairs[i], ",")
		}
		mounts = append(mounts, StagedMount{Destination: pairs[i+1], Propagation: propagation})
	}

	return args[0], mounts, nil
}

// PlaceMountsHook runs the place-mounts hook. libcontainer runs the hook after
// its mounts, before the pivot.
//
// Arguments:
//   - args: the arguments of the hook after PlaceMountsArgv, as
//     placeMountsArgs builds them.
//
// Returns:
//   - an error when args is malformed, or when placeStagedMounts fails.
func PlaceMountsHook(args []string) error {
	monRootfs, mounts, err := parsePlaceMountsArgs(args)
	if err != nil {
		return err
	}

	return placeStagedMounts(monRootfs, mounts)
}

// placeStagedMounts moves each staged mount to its destination, in order, and
// then applies the propagation options of the mount. The lookup of a
// destination stays inside the container's rootfs, and an fd pins each mount
// point. At the end, placeStagedMounts removes the staging tmpfs.
//
// Arguments:
//   - monRootfs: the path of the monitor rootfs, before the pivot.
//   - mounts: the staged mounts, in order. mounts[i] belongs to the mount at
//     stagedMountPath(i).
//
// Returns:
//   - an error when monRootfs is not absolute, when the container's rootfs or
//     a staged mount can not be opened, when a destination can not be opened
//     or created, when a destination is the container's rootfs, when a
//     propagation option is unknown or can not be applied, or when a move or
//     the removal of the staging tmpfs fails. The removal fails when a staged
//     mount is left on the staging tmpfs.
func placeStagedMounts(monRootfs string, mounts []StagedMount) error {
	// A relative monRootfs would resolve against the working directory.
	if !filepath.IsAbs(monRootfs) {
		return fmt.Errorf("the monitor rootfs %q is not an absolute path", monRootfs)
	}
	rootPath := filepath.Join(monRootfs, containerRootfsMountPath)
	root, err := os.OpenFile(rootPath, unix.O_PATH|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return fmt.Errorf("failed to open the container rootfs %s: %w", rootPath, err)
	}
	defer root.Close()
	rootFi, err := root.Stat()
	if err != nil {
		return fmt.Errorf("failed to get info of the container rootfs %s: %w", rootPath, err)
	}

	for i, m := range mounts {
		staged := filepath.Join(monRootfs, stagedMountPath(i))
		err = placeMount(root, rootFi, staged, m)
		if err != nil {
			return fmt.Errorf("failed to place the mount at %s: %w", m.Destination, err)
		}
	}

	// Every staged mount is placed, and the staging tmpfs is empty. Without
	// MNT_DETACH, a staged mount left on the tmpfs fails the unmount.
	stagingPath := filepath.Join(monRootfs, mountStagingPath)
	err = unix.Unmount(stagingPath, unix.UMOUNT_NOFOLLOW)
	if err != nil {
		return fmt.Errorf("failed to unmount %s: %w", stagingPath, err)
	}
	err = unix.Rmdir(stagingPath)
	if err != nil {
		return fmt.Errorf("failed to remove %s: %w", stagingPath, err)
	}

	return nil
}

// placeMount moves one staged mount to its destination and then applies the
// propagation options of the mount.
//
// Arguments:
//   - root: an O_PATH fd of the container's rootfs.
//   - rootFi: the FileInfo of root.
//   - staged: the path of the staged mount. The path crosses only directories
//     of urunc.
//   - m: the destination inside the container's rootfs and the propagation
//     options.
//
// Returns:
//   - an error when staged or the destination can not be opened, when the
//     destination is the container's rootfs, when the move fails, or when a
//     propagation option is unknown or can not be applied.
func placeMount(root *os.File, rootFi os.FileInfo, staged string, m StagedMount) error {
	src, err := os.OpenFile(staged, unix.O_PATH|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer src.Close()

	fi, err := src.Stat()
	if err != nil {
		return err
	}

	dst, err := openMountpoint(root, m.Destination, fi.IsDir())
	if err != nil {
		return fmt.Errorf("failed to open the mount point: %w", err)
	}
	defer dst.Close()

	err = checkNotRootfs(rootFi, dst)
	if err != nil {
		return err
	}

	err = moveMount(src, dst)
	if err != nil {
		return err
	}

	// After the move, src is the root of the mount at the destination.
	return setPropagation(src, m.Propagation)
}

// setPropagation applies propagation options to a mount, in order. The fd
// link in procfs leads to the mount of the fd, and no path of the container
// is resolved. runc reaches the mount through an fd link in procfs too.
//
// Arguments:
//   - mnt: an fd of the root of the mount.
//   - options: the propagation options, such as "rprivate".
//
// Returns:
//   - an error when an option is not a propagation option, or when the mount
//     call fails.
func setPropagation(mnt *os.File, options []string) error {
	path := "/proc/self/fd/" + strconv.Itoa(int(mnt.Fd()))
	for _, o := range options {
		flag, err := mapRootfsPropagationFlag(o)
		if err != nil {
			return err
		}
		err = unix.Mount("", path, "", uintptr(flag), "")
		if err != nil {
			return fmt.Errorf("failed to set the propagation %s: %w", o, err)
		}
	}

	return nil
}

// checkNotRootfs refuses the container's rootfs as a mount point. A mount there
// would cover the whole rootfs. runc refuses such a mount point too.
//
// Arguments:
//   - rootFi: the FileInfo of the container's rootfs.
//   - mountpoint: an fd of the mount point.
//
// Returns:
//   - an error when mountpoint is the container's rootfs, or when the stat of
//     mountpoint fails.
func checkNotRootfs(rootFi os.FileInfo, mountpoint *os.File) error {
	fi, err := mountpoint.Stat()
	if err != nil {
		return err
	}
	if os.SameFile(fi, rootFi) {
		return errors.New("the mount point is the container's rootfs")
	}

	return nil
}

// moveMount moves the mount at src onto dst. Both are fds, and no path is
// resolved again. Linux before 5.2 has no move_mount and returns ENOSYS. An
// outer seccomp filter that does not know move_mount can return EPERM. In both
// cases moveMount falls back to moveMountByProcfs.
//
// Arguments:
//   - src: an fd of the root of the mount to move.
//   - dst: an fd of the mount point.
//
// Returns:
//   - an error when the move fails.
func moveMount(src *os.File, dst *os.File) error {
	err := unix.MoveMount(int(src.Fd()), "", int(dst.Fd()), "", unix.MOVE_MOUNT_F_EMPTY_PATH|unix.MOVE_MOUNT_T_EMPTY_PATH)
	if !errors.Is(err, unix.ENOSYS) && !errors.Is(err, unix.EPERM) {
		return err
	}

	return moveMountByProcfs(src, dst)
}

// moveMountByProcfs moves the mount at src onto dst with MS_MOVE. The fd links
// in procfs lead to the same files as the fds.
//
// Arguments:
//   - src: an fd of the root of the mount to move.
//   - dst: an fd of the mount point.
//
// Returns:
//   - an error when the move fails.
func moveMountByProcfs(src *os.File, dst *os.File) error {
	srcPath := "/proc/self/fd/" + strconv.Itoa(int(src.Fd()))
	dstPath := "/proc/self/fd/" + strconv.Itoa(int(dst.Fd()))

	return unix.Mount(srcPath, dstPath, "", unix.MS_MOVE, "")
}

// openMountpoint opens a mount point inside the container's rootfs, as runc
// does. Every lookup stays inside root. A missing mount point is created.
//
// Arguments:
//   - root: an O_PATH fd of the container's rootfs.
//   - dest: the mount point inside root. dest is absolute and clean.
//   - isDir: whether a missing mount point is a directory. Otherwise the mount
//     point is an empty file.
//
// Returns:
//   - an fd of the mount point.
//   - an error when the lookup fails, for example on a dangling symlink, or
//     when the creation fails.
func openMountpoint(root *os.File, dest string, isDir bool) (*os.File, error) {
	f, err := pathrs.OpenatInRoot(root, dest)
	if err == nil {
		return f, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if isDir {
		return pathrs.MkdirAllHandle(root, dest, 0o755)
	}

	parent, err := pathrs.MkdirAllHandle(root, filepath.Dir(dest), 0o755)
	if err != nil {
		return nil, err
	}
	defer parent.Close()

	// O_EXCL does not follow a symlink and fails on an existing path.
	fd, err := unix.Openat(int(parent.Fd()), filepath.Base(dest), unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_RDONLY|unix.O_CLOEXEC, 0o644)
	if err != nil {
		return nil, err
	}

	return os.NewFile(uintptr(fd), dest), nil
}
