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
	"os"
	"path/filepath"
	"testing"

	"github.com/opencontainers/runtime-spec/specs-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urunc-dev/urunc/pkg/unikontainers/internal/confinedfd"
	"golang.org/x/sys/unix"
)

func TestIsBindMount(t *testing.T) {
	t.Parallel()

	// Docker spells a volume as type bind with an rbind option.
	assert.True(t, isBindMount(specs.Mount{Type: "bind", Options: []string{"rbind", "ro"}}))
	// nerdctl and containerd spell a volume as type none with an rbind option.
	assert.True(t, isBindMount(specs.Mount{Type: "none", Options: []string{"rbind", "rprivate", "rw"}}))
	assert.True(t, isBindMount(specs.Mount{Options: []string{"bind"}}))
	// The options alone decide: a bind or rbind Type without such an option is
	// not a bind mount.
	assert.False(t, isBindMount(specs.Mount{Type: "bind"}))
	assert.False(t, isBindMount(specs.Mount{Type: "rbind", Options: []string{"rw"}}))
	assert.False(t, isBindMount(specs.Mount{Type: "tmpfs", Options: []string{"nosuid"}}))
	assert.False(t, isBindMount(specs.Mount{Type: "proc"}))

	// rebaseBindMounts re-roots such volumes under the shared rootfs.
	dir := t.TempDir()
	vol := t.TempDir()
	mounts, _, err := rebaseBindMounts(dir, []specs.Mount{
		{Type: "none", Source: vol, Destination: "/data", Options: []string{"rbind", "rw"}},
	})
	require.NoError(t, err)
	require.Len(t, mounts, 1)
	assert.Equal(t, vol, mounts[0].Source)
	assert.Equal(t, containerRootfsMountPath+"/data", mounts[0].Destination)
}

func TestOnlyBindMounts(t *testing.T) {
	t.Parallel()

	vol := t.TempDir()
	file := filepath.Join(vol, "file")
	require.NoError(t, os.WriteFile(file, []byte("data"), 0o600))

	mounts := []specs.Mount{
		{Type: "bind", Source: vol, Destination: "/data", Options: []string{"rbind"}},
		{Type: "none", Source: file, Destination: "/etc/file", Options: []string{"bind", "ro"}},
		{Type: "tmpfs", Source: "tmpfs", Destination: "/tmp"},
		{Type: "sysfs", Source: "sysfs", Destination: "/sys"},
		// Rootless runtimes emit an rbind of the host's /sys in place of sysfs.
		{Type: "none", Source: "/sys", Destination: "/sys", Options: []string{"rbind", "nosuid", "noexec", "nodev", "ro"}},
		{Type: "bind", Source: "/proc", Destination: "/host/proc", Options: []string{"rbind"}},
		{Type: "bind", Source: "/proc/cpuinfo", Destination: "/cpuinfo", Options: []string{"bind"}},
	}
	// Kernel filesystems mounted on their own, e.g. cgroupfs under /sys, when
	// this host has them.
	for _, kfs := range []struct {
		path  string
		magic int64
	}{
		{"/sys/fs/cgroup", unix.CGROUP2_SUPER_MAGIC},
		{"/sys/kernel/config", configfsMagic},
		{"/sys/fs/fuse/connections", fusectlMagic},
		{"/dev/mqueue", mqueueMagic},
		{"/sys/fs/selinux", unix.SELINUX_MAGIC},
	} {
		var st unix.Statfs_t
		if unix.Statfs(kfs.path, &st) == nil && int64(st.Type) == kfs.magic {
			mounts = append(mounts, specs.Mount{Type: "bind", Source: kfs.path, Destination: "/host" + kfs.path, Options: []string{"rbind"}})
		}
	}

	result, err := onlyBindMounts(mounts)
	require.NoError(t, err)
	require.Len(t, result, 2)
	assert.Equal(t, vol, result[0].Source)
	assert.Equal(t, file, result[1].Source)

	_, err = onlyBindMounts([]specs.Mount{
		{Type: "bind", Source: filepath.Join(vol, "missing"), Destination: "/missing", Options: []string{"rbind"}},
	})
	assert.Error(t, err)

	// A bind or rbind Type without such an option, as `ctr run --mount
	// type=bind,...` emits, is an error rather than a silently dropped volume.
	for _, typ := range []string{"bind", "rbind"} {
		_, err = onlyBindMounts([]specs.Mount{
			{Type: typ, Source: vol, Destination: "/data", Options: []string{"rw"}},
		})
		assert.ErrorContains(t, err, "no bind or rbind option")
	}
}

func TestCopyMountfilesSkipsSpecialFiles(t *testing.T) {
	t.Parallel()

	src := t.TempDir()
	file := filepath.Join(src, "file")
	require.NoError(t, os.WriteFile(file, []byte("data"), 0o600))
	fifo := filepath.Join(src, "fifo")
	require.NoError(t, unix.Mkfifo(fifo, 0o600))

	assert.ErrorIs(t, fileFromHost(t.TempDir(), fifo, "/fifo"), errSourceNotRegular)
	assert.ErrorIs(t, fileFromHost(t.TempDir(), "/dev/null", "/dev/null"), errSourceNotRegular)
	assert.ErrorIs(t, fileFromHost(t.TempDir(), src, "/data"), errSourceNotRegular)

	target := t.TempDir()
	require.NoError(t, copyMountfiles(target, []specs.Mount{
		{Type: "none", Source: file, Destination: "/etc/file", Options: []string{"rbind"}},
		{Type: "none", Source: fifo, Destination: "/run/fifo", Options: []string{"rbind"}},
		{Type: "bind", Source: "/dev/null", Destination: "/dev/null", Options: []string{"rbind"}},
		{Type: "none", Source: src, Destination: "/data", Options: []string{"rbind"}},
	}))

	content, err := os.ReadFile(filepath.Join(target, "etc/file"))
	require.NoError(t, err)
	assert.Equal(t, "data", string(content))
	assert.NoFileExists(t, filepath.Join(target, "run/fifo"))
	assert.NoFileExists(t, filepath.Join(target, "dev/null"))
}

// The image controls the target of a copy. A target that is not a regular file
// fails the copy instead of being skipped, and a FIFO fails at once instead of
// blocking.
func TestCopyMountfilesRefusesNonRegularTarget(t *testing.T) {
	t.Parallel()

	src := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(src, []byte("data"), 0o600))

	for _, target := range []string{"/fifo", "/dir", "/link"} {
		rootfs := t.TempDir()
		require.NoError(t, unix.Mkfifo(filepath.Join(rootfs, "fifo"), 0o600))
		require.NoError(t, os.Mkdir(filepath.Join(rootfs, "dir"), 0o755))
		require.NoError(t, os.Symlink("fifo", filepath.Join(rootfs, "link")))

		err := copyMountfiles(rootfs, []specs.Mount{
			{Type: "bind", Source: src, Destination: target, Options: []string{"rbind"}},
		})
		assert.ErrorIs(t, err, confinedfd.ErrNotRegular, target)
	}
}

// An existing target is truncated, so no old content remains after the copy.
func TestCopyMountfilesOverwritesTarget(t *testing.T) {
	t.Parallel()

	src := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(src, []byte("data"), 0o640)) //nolint:gosec // a non-default mode, to check it is kept
	rootfs := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(rootfs, "etc"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(rootfs, "etc/file"), []byte("old content"), 0o600))

	require.NoError(t, copyMountfiles(rootfs, []specs.Mount{
		{Type: "bind", Source: src, Destination: "/etc/file", Options: []string{"rbind"}},
	}))

	content, err := os.ReadFile(filepath.Join(rootfs, "etc/file"))
	require.NoError(t, err)
	assert.Equal(t, "data", string(content))
	info, err := os.Stat(filepath.Join(rootfs, "etc/file"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o640), info.Mode().Perm())
}

// A symlink at the target resolves inside the rootfs, as the guest resolves
// it. The test covers an absolute symlink and a symlink to a missing file.
func TestCopyMountfilesTargetStaysInsideRootfs(t *testing.T) {
	t.Parallel()

	src := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(src, []byte("data"), 0o600))
	outside := filepath.Join(t.TempDir(), "hosts")
	require.NoError(t, os.WriteFile(outside, []byte("host"), 0o600))
	rootfs := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(rootfs, "etc"), 0o755))
	require.NoError(t, os.Symlink(outside, filepath.Join(rootfs, "etc/hosts")))
	require.NoError(t, os.Symlink("../run/resolve/stub", filepath.Join(rootfs, "etc/resolv.conf")))

	require.NoError(t, copyMountfiles(rootfs, []specs.Mount{
		{Type: "bind", Source: src, Destination: "/etc/hosts", Options: []string{"rbind"}},
		{Type: "bind", Source: src, Destination: "/etc/resolv.conf", Options: []string{"rbind"}},
	}))

	content, err := os.ReadFile(outside)
	require.NoError(t, err)
	assert.Equal(t, "host", string(content))
	for _, path := range []string{outside, "run/resolve/stub"} {
		content, err = os.ReadFile(filepath.Join(rootfs, path))
		require.NoError(t, err, path)
		assert.Equal(t, "data", string(content), path)
	}
}

// A device node at the copy target must fail the copy before the open. Only
// root can create a device node.
func TestCopyMountfilesRefusesDeviceTargetAsRoot(t *testing.T) {
	requireRoot(t)

	src := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(src, []byte("data"), 0o600))
	rootfs := t.TempDir()
	// The character device 1:3 is /dev/null.
	require.NoError(t, unix.Mknod(filepath.Join(rootfs, "null"), unix.S_IFCHR|0o666, int(unix.Mkdev(1, 3)))) //#nosec G115 -- constant device number

	err := copyMountfiles(rootfs, []specs.Mount{
		{Type: "bind", Source: src, Destination: "/null", Options: []string{"rbind"}},
	})
	assert.ErrorIs(t, err, confinedfd.ErrNotRegular)
}

// createMountPoint creates a missing mount point and keeps an existing one. The
// image controls the mount points under the container's rootfs. A FIFO there
// stays untouched, since an open of the FIFO would block.
func TestCreateMountPoint(t *testing.T) {
	t.Parallel()

	srcDir := t.TempDir()
	srcFile := filepath.Join(srcDir, "file")
	require.NoError(t, os.WriteFile(srcFile, []byte("data"), 0o600))
	fileBind := specs.Mount{Type: "bind", Source: srcFile, Options: []string{"rbind"}}
	dirBind := specs.Mount{Type: "bind", Source: srcDir, Options: []string{"rbind"}}

	tests := []struct {
		name        string
		mount       specs.Mount
		dest        string
		wantType    os.FileMode
		wantContent string
	}{
		{name: "missing file", mount: fileBind, dest: "/etc/hosts", wantType: 0},
		{name: "existing file", mount: fileBind, dest: "/file", wantType: 0, wantContent: "old"},
		{name: "existing FIFO", mount: fileBind, dest: "/fifo", wantType: os.ModeNamedPipe},
		{name: "missing directory of a bind mount", mount: dirBind, dest: "/data/sub", wantType: os.ModeDir},
		{name: "missing directory of a tmpfs", mount: specs.Mount{Type: "tmpfs", Source: "tmpfs"}, dest: "/tmp", wantType: os.ModeDir},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rootfs := t.TempDir()
			require.NoError(t, unix.Mkfifo(filepath.Join(rootfs, "fifo"), 0o600))
			require.NoError(t, os.WriteFile(filepath.Join(rootfs, "file"), []byte("old"), 0o600))

			require.NoError(t, createMountPoint(rootfs, tc.dest, tc.mount))

			path := filepath.Join(rootfs, tc.dest)
			info, err := os.Lstat(path)
			require.NoError(t, err)
			assert.Equal(t, tc.wantType, info.Mode().Type())
			if tc.wantType == 0 {
				content, err := os.ReadFile(path)
				require.NoError(t, err)
				assert.Equal(t, tc.wantContent, string(content))
			}
		})
	}
}

// The lookup of a mount point stays inside the rootfs. An absolute symlink
// leads to the same path in the rootfs, which the image lacks here.
func TestCreateMountPointStaysInsideRootfs(t *testing.T) {
	t.Parallel()

	src := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(src, []byte("data"), 0o600))
	outside := t.TempDir()
	rootfs := t.TempDir()
	require.NoError(t, os.Symlink(outside, filepath.Join(rootfs, "link")))

	err := createMountPoint(rootfs, "/link/file", specs.Mount{Type: "bind", Source: src, Options: []string{"rbind"}})
	assert.Error(t, err)
	entries, err := os.ReadDir(outside)
	require.NoError(t, err)
	assert.Empty(t, entries)
}

// The bind mounts of a shared-fs rootfs without nesting go through applyMounts.
// A FIFO or a device node of the image at a destination becomes the mount
// point: the open never reaches the node, and the bind mount covers the node.
func TestApplyMountsOverSpecialFilesAsRoot(t *testing.T) {
	t.Parallel()
	enterMountNamespace(t)

	tmp := mountedTempDir(t)
	image := filepath.Join(tmp, "image")
	monRootfs := filepath.Join(tmp, "monRootfs")
	require.NoError(t, os.MkdirAll(filepath.Join(image, "etc"), 0o755))
	require.NoError(t, os.Mkdir(monRootfs, 0o755))
	require.NoError(t, unix.Mkfifo(filepath.Join(image, "etc/hosts"), 0o600))
	// The character device 1:3 is /dev/null.
	require.NoError(t, unix.Mknod(filepath.Join(image, "etc/hostname"), unix.S_IFCHR|0o666, int(unix.Mkdev(1, 3)))) //#nosec G115 -- constant device number

	var specMounts []specs.Mount
	for _, dest := range []string{"/etc/hosts", "/etc/hostname"} {
		src := filepath.Join(tmp, filepath.Base(dest))
		require.NoError(t, os.WriteFile(src, []byte(filepath.Base(dest)), 0o600))
		specMounts = append(specMounts, specs.Mount{Type: "bind", Source: src, Destination: dest, Options: []string{"rbind"}})
	}
	s := sharedfsRootfs{mountedPath: image, sfsType: "9pfs", mounts: specMounts}
	mounts, dests, err := s.getMounts()
	require.NoError(t, err)
	require.Nil(t, dests)

	require.NoError(t, applyMounts(monRootfs, mounts))

	for _, name := range []string{"hosts", "hostname"} {
		content, err := os.ReadFile(filepath.Join(monRootfs, "cntrRootfs/etc", name))
		require.NoError(t, err, name)
		assert.Equal(t, name, string(content))
	}
}
