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
//
// Parts of this file have been taken from
// https://github.com/opencontainers/runc/blob/8eb2f43047ce24f06a4cbfd9af4aaedab1062bfb/libcontainer/rootfs_linux.go
// which comes with an Apache 2.0 license. For more information check runc's
// licence.

package unikontainers

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"

	"github.com/containerd/containerd/v2/core/mount"
	"github.com/moby/sys/userns"
	"golang.org/x/sys/unix"

	"github.com/opencontainers/runtime-spec/specs-go"
	"github.com/urunc-dev/urunc/pkg/unikontainers/internal/confinedfd"
)

// errSourceNotRegular reports a bind mount source with no content to copy.
// copyMountfiles skips such a source. A target that is not a regular file is
// confinedfd.ErrNotRegular instead, and it aborts the copy.
var errSourceNotRegular = errors.New("the bind mount source is not a regular file")

// setupDevices creates every device from the list inside monitor's rootfs
func setupDevices(monRootfs string, devices []specs.LinuxDevice, needsTAP bool) error {
	for _, dev := range devices {
		if !needsTAP && (dev.Path == "/dev/net/tun" || dev.Path == vhostNetDevPath) {
			continue
		}
		err := setupDev(monRootfs, dev)
		if err != nil {
			return err
		}
	}

	return nil
}

// setupDev sets up one new device in the container's rootfs.
// This function will get the major and minor number of
// the device from the host's rootfs and it will replicate the device
// inside the container's rootfs.
// When running in a user namespace, urunc bind-mounts the host device node
// instead of using mknod.
func setupDev(monRootfs string, dev specs.LinuxDevice) error {
	// In a user namespace, always bind-mount the existing host device node.
	// Only MS_BIND is used here (no extra flags) to mirror runc's device handling.
	if userns.RunningInUserNS() {
		return applyMount(monRootfs, bindMount(dev.Path, dev.Path, false, false))
	}

	var devType uint32
	switch dev.Type {
	case "c":
		devType = unix.S_IFCHR
	case "b":
		devType = unix.S_IFBLK
	default:
		return fmt.Errorf("%s is not a device node", dev.Path)
	}

	// Set the correct target path
	relHostPath, err := filepath.Rel("/", dev.Path)
	if err != nil {
		return fmt.Errorf("failed to get relative path of %s to /: %w", dev.Path, err)
	}
	dstPath := filepath.Join(monRootfs, relHostPath)
	// If the device is not at /dev but further down the tree, create
	// the necessary directories
	if filepath.Dir(dev.Path) != "/dev" {
		dstDir := filepath.Dir(dstPath)
		err = os.MkdirAll(dstDir, 0755)
		if err != nil {
			return fmt.Errorf("failed to create directory %s: %w", dstDir, err)
		}
	}

	if dev.FileMode == nil {
		return fmt.Errorf("reference of %s FileMode is nil", dev.Path)
	}
	// Create the new device node
	permBits := uint32(*dev.FileMode) & 0o777
	if dev.Major < 0 || dev.Major > math.MaxUint32 ||
		dev.Minor < 0 || dev.Minor > math.MaxUint32 {
		return fmt.Errorf("device number out of range for %s: major=%d minor=%d", dstPath, dev.Major, dev.Minor)
	}
	newDev := unix.Mkdev(uint32(dev.Major), uint32(dev.Minor)) //#nosec G115 -- device numbers validated previously
	if newDev > uint64(math.MaxInt) {
		return fmt.Errorf("device number for %s too large: %d", dstPath, newDev)
	}
	err = unix.Mknod(dstPath, devType|permBits, int(newDev)) //#nosec G115 -- device numbers validated previously
	if err != nil {
		return fmt.Errorf("failed to make device node %s: %w", dstPath, err)
	}

	// Set up permissions, adding rw for others to ensure that any user can
	// read/write them. This is helpful for non-root monitor execution and
	// removes the burden of getting kvm/block group id
	permBits |= 0o006
	err = unix.Chmod(dstPath, permBits)
	if err != nil {
		return fmt.Errorf("failed to chmod %s: %w", dstPath, err)
	}

	if dev.UID == nil {
		return fmt.Errorf("reference of %s UID is nil", dev.Path)
	}
	if dev.GID == nil {
		return fmt.Errorf("reference of %s GID is nil", dev.Path)
	}
	// Set the owner as in the original file
	err = os.Chown(dstPath, int(*dev.UID), int(*dev.GID))
	if err != nil {
		return fmt.Errorf("failed to chown %s: %w", dstPath, err)
	}

	return nil
}

// fileFromHost copies a regular file of the host into the container rootfs,
// with the permissions and the ownership of the original file.
//
// The source and the target fail in different ways. A source that is not a
// regular file, such as a directory, socket, FIFO or device node, has no
// content to copy, and fileFromHost skips it with errSourceNotRegular. The
// image controls the target instead. An existing target that is not a regular
// file is an error that wraps confinedfd.ErrNotRegular, so the caller does not
// skip it.
//
// Arguments:
//   - rootfs: the container rootfs.
//   - hostPath: the file to copy, on the host.
//   - target: the path of the copy inside rootfs. If target is empty, the copy
//     is placed at hostPath inside rootfs.
//
// Returns:
//   - errSourceNotRegular when hostPath is not a regular file.
//   - another error when hostPath can not be read, or when the target can not
//     be opened, created or written.
func fileFromHost(rootfs string, hostPath string, target string) error {
	// Only a regular file has content to copy: a directory would need a
	// recursive copy, opening a FIFO blocks, opening a socket fails with ENXIO
	// and reading a device like /dev/urandom never ends. OpenHostWithStat
	// checks the opened inode. The mode, the owner and the size also come
	// from that inode.
	source, fileInfo, err := confinedfd.OpenHostWithStat(hostPath)
	if errors.Is(err, confinedfd.ErrNotRegular) {
		return errSourceNotRegular
	}
	if err != nil {
		return err
	}
	defer source.Close()

	if target == "" {
		// Set the correct path
		target, err = filepath.Rel("/", hostPath)
		if err != nil {
			return fmt.Errorf("failed to get relative path of %s to /: %w", hostPath, err)
		}
	}

	dst, err := openCopyTarget(rootfs, target)
	if err != nil {
		return fmt.Errorf("failed to open target %s: %w", target, err)
	}
	defer dst.Close()

	// The copy stops at the size from the stat, even if the file grows.
	_, err = io.CopyN(dst, source, fileInfo.Size)
	if err != nil {
		return fmt.Errorf("failed to copy file %s: %w", hostPath, err)
	}

	// Set up the permissions and ownership to match the original file.
	err = unix.Fchmod(int(dst.Fd()), fileInfo.Mode)
	if err != nil {
		return fmt.Errorf("failed to chmod %s: %w", target, err)
	}

	err = dst.Chown(int(fileInfo.Uid), int(fileInfo.Gid))
	if err != nil {
		return fmt.Errorf("failed to chown %s: %w", target, err)
	}

	return nil
}

// openCopyTarget opens the target of a copy inside the container rootfs for
// writing.
//
// Arguments:
//   - rootfs: the container rootfs.
//   - target: the target inside rootfs. A symlink at target resolves inside
//     rootfs, as the guest resolves it. An existing target is truncated, and
//     a missing target is created with its parent directories.
//
// Returns:
//   - the target, open for writing.
//   - an error when the target exists and is not a regular file, or when the
//     target can not be opened or created.
func openCopyTarget(rootfs string, target string) (*os.File, error) {
	// Images link files like /etc/resolv.conf to a missing file.
	// resolveInRootfs finds the missing file, which Create can not do through
	// the symlink. The fd-based calls below keep the lookup inside rootfs.
	resolved, err := resolveInRootfs(rootfs, target)
	if err != nil {
		return nil, err
	}

	root, err := confinedfd.OpenRoot(rootfs)
	if err != nil {
		return nil, err
	}
	defer root.Close()

	dst, err := confinedfd.OpenAt(root, resolved, os.O_WRONLY|os.O_TRUNC)
	if !errors.Is(err, os.ErrNotExist) {
		return dst, err
	}

	return confinedfd.Create(root, resolved, os.O_WRONLY, 0o644)
}

// mapRootfsPropagationFlag retrieves the propagation flags of the rootfs
// from the container's configuration
func mapRootfsPropagationFlag(value string) (int, error) {
	mountPropagationMapping := map[string]int{
		"rprivate":    unix.MS_PRIVATE | unix.MS_REC,
		"private":     unix.MS_PRIVATE,
		"rslave":      unix.MS_SLAVE | unix.MS_REC,
		"slave":       unix.MS_SLAVE,
		"rshared":     unix.MS_SHARED | unix.MS_REC,
		"shared":      unix.MS_SHARED,
		"runbindable": unix.MS_UNBINDABLE | unix.MS_REC,
		"unbindable":  unix.MS_UNBINDABLE,
	}

	propagation, exists := mountPropagationMapping[value]
	if !exists {
		return 0, fmt.Errorf("rootfsPropagation=%s is not supported", value)
	}

	return propagation, nil
}

// mapVFSFlag maps a per-mount VFS mount option to its mount(2) flag bit and
// whether the option clears the flag rather than setting it (e.g. "rw" clears
// the read-only flag set by "ro"). It returns an error for options that are not
// VFS flags.
func mapVFSFlag(value string) (flag uintptr, clear bool, err error) {
	vfsFlagMapping := map[string]struct {
		clear bool
		flag  uintptr
	}{
		"ro":            {false, unix.MS_RDONLY},
		"rw":            {true, unix.MS_RDONLY},
		"nosuid":        {false, unix.MS_NOSUID},
		"suid":          {true, unix.MS_NOSUID},
		"nodev":         {false, unix.MS_NODEV},
		"dev":           {true, unix.MS_NODEV},
		"noexec":        {false, unix.MS_NOEXEC},
		"exec":          {true, unix.MS_NOEXEC},
		"noatime":       {false, unix.MS_NOATIME},
		"atime":         {true, unix.MS_NOATIME},
		"nodiratime":    {false, unix.MS_NODIRATIME},
		"diratime":      {true, unix.MS_NODIRATIME},
		"relatime":      {false, unix.MS_RELATIME},
		"norelatime":    {true, unix.MS_RELATIME},
		"strictatime":   {false, unix.MS_STRICTATIME},
		"nostrictatime": {true, unix.MS_STRICTATIME},
		"nosymfollow":   {false, unix.MS_NOSYMFOLLOW},
		"symfollow":     {true, unix.MS_NOSYMFOLLOW},
		"sync":          {false, unix.MS_SYNCHRONOUS},
		"async":         {true, unix.MS_SYNCHRONOUS},
		"dirsync":       {false, unix.MS_DIRSYNC},
		"mand":          {false, unix.MS_MANDLOCK},
		"nomand":        {true, unix.MS_MANDLOCK},
		"silent":        {false, unix.MS_SILENT},
		"loud":          {true, unix.MS_SILENT},
		"lazytime":      {false, unix.MS_LAZYTIME},
		"nolazytime":    {true, unix.MS_LAZYTIME},
		"iversion":      {false, unix.MS_I_VERSION},
		"noiversion":    {true, unix.MS_I_VERSION},
	}

	f, exists := vfsFlagMapping[value]
	if !exists {
		return 0, false, fmt.Errorf("%s is not a supported vfs mount flag", value)
	}

	return f.flag, f.clear, nil
}

// Get the set of mount flags that are set on the mount that contains the given
// path and are locked by CL_UNPRIVILEGED. This is necessary to ensure that
// bind-mounting "with options" will not fail with user namespaces, due to
// kernel restrictions that require user namespace mounts to preserve
// CL_UNPRIVILEGED locked flags.
// Similar to
// https://github.com/opencontainers/umoci/blob/f5d1219acaf67127ebacf6306776d3ff465735ea/oci/config/convert/utils_linux.go#L33
// but returns the uintptr to use in mount later.
func getUnprivilegedMountFlags(path string) (uintptr, error) {
	var st unix.Statfs_t
	err := unix.Statfs(path, &st)
	if err != nil {
		return 0, err
	}

	// statfs reports ST_* flags. They match the corresponding MS_* values for
	// most flags, but ST_RELATIME (0x1000) differs from MS_RELATIME (0x200000),
	// so map each ST_* bit that statfs reports to the MS_* flag used for the
	// remount explicitly.
	lockedFlags := []struct {
		st int64
		ms uintptr
	}{
		{unix.ST_RDONLY, unix.MS_RDONLY},
		{unix.ST_NODEV, unix.MS_NODEV},
		{unix.ST_NOEXEC, unix.MS_NOEXEC},
		{unix.ST_NOSUID, unix.MS_NOSUID},
		{unix.ST_NOATIME, unix.MS_NOATIME},
		{unix.ST_RELATIME, unix.MS_RELATIME},
		{unix.ST_NODIRATIME, unix.MS_NODIRATIME},
	}

	var flags uintptr
	for _, f := range lockedFlags {
		if st.Flags&f.st == f.st {
			flags |= f.ms
		}
	}

	// With neither noatime nor relatime set, the source uses strictatime;
	// preserve it explicitly so a rootless remount of a strictatime-locked source
	// is not rejected with EPERM.
	if flags&(unix.MS_NOATIME|unix.MS_RELATIME) == 0 {
		flags |= unix.MS_STRICTATIME
	}

	return flags, nil
}

// rootfsParentMountPrivate ensures rootfs parent mount is private.
// This is needed for two reasons:
//   - pivot_root() will fail if parent mount is shared;
//   - when we bind mount rootfs, if its parent is not private, the new mount
//     will propagate (leak!) to parent namespace and we don't want that.
func rootfsParentMountPrivate(path string) error {
	var err error
	// Assuming path is absolute and clean.
	// Any error other than EINVAL means we failed,
	// and EINVAL means this is not a mount point, so traverse up until we
	// find one.
	for {
		err = unix.Mount("", path, "", unix.MS_PRIVATE, "")
		if err == nil {
			return nil
		}
		if err != unix.EINVAL || path == "/" {
			break
		}
		path = filepath.Dir(path)
	}

	return fmt.Errorf("could not remount as private the parent mount of %s", path)
}

// prepareRoot prepares the directory of the container's rootfs to safely pivot
// chroot to it.
func prepareRoot(path string, rootfsPropagation string) error {
	flag := unix.MS_SLAVE | unix.MS_REC
	if rootfsPropagation != "" {
		var err error

		flag, err = mapRootfsPropagationFlag(rootfsPropagation)
		if err != nil {
			return err
		}
	}

	err := unix.Mount("", "/", "", uintptr(flag), "")
	if err != nil {
		return err
	}

	err = rootfsParentMountPrivate(path)
	if err != nil {
		return err
	}

	return unix.Mount(path, path, "bind", unix.MS_BIND|unix.MS_REC, "")
}

// applyMounts sets up every mount specified in the mounts argument inside the
// directory of rootfsPath.
func applyMounts(rootfsPath string, mounts []specs.Mount) error {
	for _, m := range mounts {
		err := applyMount(rootfsPath, m)
		if err != nil {
			// NOTE: We do not cleanup here because we assume that
			// a mount namespace was declared and we are inside one.
			// Therefore, after a fail, we will exit reexec (the only
			// process inside the mount namespace and therefore the
			// namespace will get removed and the kernel will cleanup
			// the mounts. Revisit this in the future and check if it
			// is urunc's responsibility to cleanup. If it is we need
			// to account for cases where a mount namespace was not
			// specified and therefore we need to manually unmount everything.
			return fmt.Errorf("failed to apply mount %s: %w", m.Source, err)
		}
	}

	return nil
}

// applyMount mounts a single entry under rootfsPath.
func applyMount(rootfsPath string, m specs.Mount) error {
	dest, err := resolveInRootfs(rootfsPath, m.Destination)
	if err != nil {
		return fmt.Errorf("failed to resolve mount target %s: %w", m.Destination, err)
	}
	target := filepath.Join(rootfsPath, dest)

	err = createMountPoint(rootfsPath, dest, m)
	if err != nil {
		return fmt.Errorf("failed to create mount target %s: %w", target, err)
	}

	// containerd's parser cannot translate propagation tokens, and the kernel
	// ignores per-mount VFS flags (nosuid, nodev, ...) when a bind is created, so
	// parse the options once and apply them manually later.
	containerdOpts, propagation, vfsFlags := splitMountOptions(m.Options, isBindMount(m))

	cm := mount.Mount{
		Type:    m.Type,
		Source:  m.Source,
		Options: containerdOpts,
	}
	err = cm.Mount(target)
	if err != nil {
		return fmt.Errorf("failed to mount %s at %s: %w", cm.Source, target, err)
	}

	// The kernel ignores per-mount VFS flags when a bind is created, so re-apply
	// them with a remount. In a user namespace the remount must preserve the
	// flags locked on the source mount, otherwise the kernel rejects it with
	// EPERM (this is what containerd's own bind remount does for us elsewhere).
	if isBindMount(m) && vfsFlags != 0 {
		remount := vfsFlags | unix.MS_BIND | unix.MS_REMOUNT
		if userns.RunningInUserNS() {
			locked, err := getUnprivilegedMountFlags(m.Source)
			if err != nil {
				return fmt.Errorf("failed to get locked mount flags of %s: %w", m.Source, err)
			}
			// Merging the locked flags means a source whose mount is locked
			// read-only forces the bind read-only even if the spec asked for rw.
			// We accept that as a trade-off to keep rootless remounts working;
			// runc instead errors out in this case.
			remount |= locked
		}
		err = unix.Mount("", target, "", remount, "")
		if err != nil {
			return fmt.Errorf("failed to apply mount flags for %s: %w", target, err)
		}
	}

	for _, pFlag := range propagation {
		err = unix.Mount("", target, "", uintptr(pFlag), "")
		if err != nil {
			return fmt.Errorf("failed to set propagation flag for %s: %w", m.Destination, err)
		}
	}

	if m.Type == "tmpfs" && slices.Contains(m.Options, "mode=1777") {
		err = os.Chmod(target, 0o777|os.ModeSticky)
		if err != nil {
			return fmt.Errorf("failed to chmod %s: %w", target, err)
		}
	}

	return nil
}

// isBindMount reports whether m is a bind mount. As the OCI runtime spec
// defines it, a mount is a bind mount if its options include "bind" or
// "rbind". Its Type is then a dummy and is ignored, as runc does.
// See the Mounts section of runtime-spec v1.2.1:
// https://github.com/opencontainers/runtime-spec/blob/524fc0e1b8ab0180e2fc9abd31837a0f4ed1fd6b/config.md#configMounts
func isBindMount(m specs.Mount) bool {
	return slices.Contains(m.Options, "bind") || slices.Contains(m.Options, "rbind")
}

// Magic numbers of host kernel filesystems that golang.org/x/sys/unix does not
// define, from the kernel's include/uapi/linux/magic.h.
const (
	configfsMagic = 0x62656570
	fusectlMagic  = 0x65735543
	mqueueMagic   = 0x19800202
)

// isHostKernelFS reports whether path resides on one of the filesystems
// through which the host kernel exposes its state and configuration (sysfs,
// procfs, cgroupfs, ...).
func isHostKernelFS(path string) (bool, error) {
	var st unix.Statfs_t
	err := unix.Statfs(path, &st)
	if err != nil {
		return false, fmt.Errorf("failed to statfs %s: %w", path, err)
	}

	// Statfs_t.Type is an int64 on amd64 and arm64; the conversion only
	// matters on architectures where it is narrower.
	switch int64(st.Type) {
	case unix.SYSFS_MAGIC,
		unix.PROC_SUPER_MAGIC,
		unix.CGROUP_SUPER_MAGIC,
		unix.CGROUP2_SUPER_MAGIC,
		unix.SECURITYFS_MAGIC,
		unix.DEBUGFS_MAGIC,
		unix.TRACEFS_MAGIC,
		unix.BPF_FS_MAGIC,
		unix.EFIVARFS_MAGIC,
		unix.PSTOREFS_MAGIC,
		unix.BINFMTFS_MAGIC,
		unix.NSFS_MAGIC,
		unix.SELINUX_MAGIC,
		unix.SMACK_MAGIC,
		configfsMagic,
		fusectlMagic,
		mqueueMagic:
		return true, nil
	}

	return false, nil
}

// onlyBindMounts returns the bind mounts among mounts, as recognized by
// isBindMount, which urunc passes to the guest. It leaves out bind mounts
// whose source resides on a host kernel filesystem, which the guest should not
// have access to. The guest has its own kernel and its own instances of these
// filesystems. Only the filesystem of the source itself is checked: kernel
// filesystems mounted below it, which an rbind brings along (e.g. /proc and
// /sys under -v /:/host), are kept, so this is not a boundary against host
// paths a mount explicitly asks for. A mount with Type "bind" or "rbind" but
// neither option is an error, as it is for runc.
func onlyBindMounts(mounts []specs.Mount) ([]specs.Mount, error) {
	var result []specs.Mount
	for _, m := range mounts {
		if !isBindMount(m) {
			// TODO: Reject such mounts once, while validating the spec in
			// New(), so that every rootfs type does, without another loop
			// over the mounts.
			if m.Type == "bind" || m.Type == "rbind" {
				return nil, fmt.Errorf("mount of %s to %s has type %q but no bind or rbind option", m.Source, m.Destination, m.Type)
			}
			continue
		}
		kernelFS, err := isHostKernelFS(m.Source)
		if err != nil {
			return nil, err
		}
		if kernelFS {
			uniklog.Warnf("skipping bind mount of %s to %s: its source is a host kernel filesystem", m.Source, m.Destination)
			continue
		}
		result = append(result, m)
	}

	return result, nil
}

// createMountPoint creates the mount point of a mount inside rootfsPath and
// keeps an existing one. The mount point can be a path of the image.
// openMountpoint looks the path up on an O_PATH fd, so a FIFO or a device node
// at the path is never opened for I/O.
//
// Arguments:
//   - rootfsPath: the path of the rootfs that holds the mount point.
//   - dest: the mount point inside rootfsPath. dest is absolute and clean.
//   - m: the mount. A bind mount of anything but a directory gets an empty
//     file as mount point. Every other mount gets a directory.
//
// Returns:
//   - an error when stat fails on the source of a bind mount, or when the
//     mount point can not be looked up or created.
func createMountPoint(rootfsPath string, dest string, m specs.Mount) error {
	isDir := true
	if isBindMount(m) {
		var st unix.Stat_t
		err := unix.Stat(m.Source, &st)
		if err != nil {
			return fmt.Errorf("failed to stat mount source %s: %w", m.Source, err)
		}
		isDir = st.Mode&unix.S_IFMT == unix.S_IFDIR
	}

	root, err := confinedfd.OpenRoot(rootfsPath)
	if err != nil {
		return err
	}
	defer root.Close()

	mountpoint, err := openMountpoint(root, dest, isDir)
	if err != nil {
		return err
	}

	return mountpoint.Close()
}

// splitMountOptions splits a mount's options into three groups: the options
// for containerd's mount package, the propagation flags, and the per-mount VFS
// flags. Propagation flags never go to containerd because it cannot parse them
// and would end up in fs-specific data. The VFS flags are where bind mounts
// differ. The kernel ignores per-mount VFS flags when a bind mount is created,
// so with isBind set these options are withheld from containerd and returned
// as flag bits for the caller to apply. For non-bind mounts the VFS options
// stay in the containerd options, since the initial mount(2) applies them; the
// returned flag bits are meaningless in that case and must be ignored.
func splitMountOptions(options []string, isBind bool) ([]string, []int, uintptr) {
	var containerdOpts []string
	var propagation []int
	var vfsFlags uintptr
	for _, o := range options {
		pFlag, err := mapRootfsPropagationFlag(o)
		if err == nil {
			propagation = append(propagation, pFlag)
			continue
		}

		flag, clear, err := mapVFSFlag(o)
		if err == nil {
			if clear {
				vfsFlags &^= flag
			} else {
				vfsFlags |= flag
			}
			// For bind mounts keep the VFS flags separate from containerd
			// and apply them later.
			if isBind {
				continue
			}
		}

		containerdOpts = append(containerdOpts, o)
	}

	return containerdOpts, propagation, vfsFlags
}
