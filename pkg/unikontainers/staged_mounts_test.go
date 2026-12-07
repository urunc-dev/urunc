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
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	pathrs "github.com/cyphar/filepath-securejoin/pathrs-lite"
	"github.com/moby/sys/mountinfo"
	"github.com/opencontainers/runtime-spec/specs-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

// outsidePlaceholder stands for a host directory outside the root. A symlink
// target or a wanted path can contain the placeholder.
const outsidePlaceholder = "{outside}"

// fsTree is a file tree for a test. Each file holds its path as content. A
// directory or a symlink target can contain outsidePlaceholder.
type fsTree struct {
	dirs  []string
	files []string
	links map[string]string
}

// create creates the tree under dir. outside replaces outsidePlaceholder.
func (tree fsTree) create(t *testing.T, dir string, outside string) {
	t.Helper()

	for _, d := range tree.dirs {
		path := filepath.Join(dir, strings.ReplaceAll(d, outsidePlaceholder, outside))
		err := os.MkdirAll(path, 0o755)
		require.NoError(t, err)
	}
	for _, f := range tree.files {
		path := filepath.Join(dir, f)
		err := os.MkdirAll(filepath.Dir(path), 0o755)
		require.NoError(t, err)
		err = os.WriteFile(path, []byte(f), 0o600)
		require.NoError(t, err)
	}
	for l, target := range tree.links {
		path := filepath.Join(dir, l)
		err := os.MkdirAll(filepath.Dir(path), 0o755)
		require.NoError(t, err)
		err = os.Symlink(strings.ReplaceAll(target, outsidePlaceholder, outside), path)
		require.NoError(t, err)
	}
}

// listTree lists every path under dir, relative to dir. dir itself is ".".
func listTree(t *testing.T, dir string) []string {
	t.Helper()

	var paths []string
	err := filepath.WalkDir(dir, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		paths = append(paths, rel)
		return nil
	})
	require.NoError(t, err)

	return paths
}

// openTestRoot opens a directory as placeStagedMounts opens the container's
// rootfs. The cleanup of the test closes the fd.
func openTestRoot(t *testing.T, dir string) *os.File {
	t.Helper()

	root, err := os.OpenFile(dir, unix.O_PATH|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	require.NoError(t, err)
	t.Cleanup(func() { root.Close() })

	return root
}

// fdPath returns the path of the file behind an fd, from the fd link in
// procfs.
func fdPath(t *testing.T, f *os.File) string {
	t.Helper()

	path, err := os.Readlink("/proc/self/fd/" + strconv.Itoa(int(f.Fd())))
	require.NoError(t, err)

	return path
}

// openMountpoint resolves and creates mount points only inside the root. The
// symlinks of a test sit in data. The directory outside the root stays empty,
// and a failed open leaves no trace.
func TestOpenMountpoint(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		tree  fsTree
		dest  string
		isDir bool
		// want is the path of the mount point, relative to the root.
		want    string
		wantErr error
	}{
		{
			name:  "existing directory",
			tree:  fsTree{dirs: []string{"data/sub"}},
			dest:  "/data/sub",
			isDir: true,
			want:  "data/sub",
		},
		{
			name:  "missing directories",
			tree:  fsTree{dirs: []string{"data"}},
			dest:  "/data/a/b",
			isDir: true,
			want:  "data/a/b",
		},
		{
			name: "existing file",
			tree: fsTree{files: []string{"data/conf"}},
			dest: "/data/conf",
			want: "data/conf",
		},
		{
			name: "missing file and its parents",
			tree: fsTree{dirs: []string{"data"}},
			dest: "/data/a/conf",
			want: "data/a/conf",
		},
		{
			name: "symlink to a host directory",
			tree: fsTree{
				dirs:  []string{outsidePlaceholder},
				links: map[string]string{"data/sub": outsidePlaceholder},
			},
			dest:  "/data/sub",
			isDir: true,
			want:  outsidePlaceholder,
		},
		{
			name: "missing directory under a symlink to a host directory",
			tree: fsTree{
				dirs:  []string{outsidePlaceholder},
				links: map[string]string{"data/link": outsidePlaceholder},
			},
			dest:  "/data/link/sub",
			isDir: true,
			want:  outsidePlaceholder + "/sub",
		},
		{
			name: "missing file under a symlink to a host directory",
			tree: fsTree{
				dirs:  []string{outsidePlaceholder},
				links: map[string]string{"data/link": outsidePlaceholder},
			},
			dest: "/data/link/conf",
			want: outsidePlaceholder + "/conf",
		},
		{
			name: "symlink above the root",
			tree: fsTree{
				dirs:  []string{"etc"},
				links: map[string]string{"data/link": "../../../../../../../etc"},
			},
			dest:  "/data/link/sub",
			isDir: true,
			want:  "etc/sub",
		},
		{
			// runc follows a symlink in the last component too.
			name:  "symlink to a directory of the image",
			tree:  fsTree{dirs: []string{"usr/lib"}, links: map[string]string{"data/sub": "/usr/lib"}},
			dest:  "/data/sub",
			isDir: true,
			want:  "usr/lib",
		},
		{
			name: "symlink to a file of the image",
			tree: fsTree{files: []string{"etc/hosts"}, links: map[string]string{"data/conf": "/etc/hosts"}},
			dest: "/data/conf",
			want: "etc/hosts",
		},
		{
			name:  "missing directory under a symlink to the root",
			tree:  fsTree{links: map[string]string{"data/link": "/"}},
			dest:  "/data/link/sub",
			isDir: true,
			want:  "sub",
		},
		{
			// checkNotRootfs refuses the root as a mount point.
			name:  "symlink to the root",
			tree:  fsTree{links: map[string]string{"data/sub": "/"}},
			dest:  "/data/sub",
			isDir: true,
			want:  ".",
		},
		{
			name:  "symlink above the root to the root",
			tree:  fsTree{links: map[string]string{"data/sub": "../../.."}},
			dest:  "/data/sub",
			isDir: true,
			want:  ".",
		},
		{
			name:  "chain of symlinks to the root",
			tree:  fsTree{links: map[string]string{"data/sub": "/hop", "hop": "data/.."}},
			dest:  "/data/sub",
			isDir: true,
			want:  ".",
		},
		{
			// pathrs-lite creates nothing through a dangling symlink.
			name:    "symlink to a host directory that the image lacks",
			tree:    fsTree{links: map[string]string{"data/sub": outsidePlaceholder}},
			dest:    "/data/sub",
			isDir:   true,
			wantErr: unix.ENOTDIR,
		},
		{
			name:    "missing directory under a dangling symlink",
			tree:    fsTree{links: map[string]string{"data/link": "/missing"}},
			dest:    "/data/link/sub",
			isDir:   true,
			wantErr: unix.ENOTDIR,
		},
		{
			// O_EXCL does not follow the symlink. No file appears at
			// the target.
			name:    "dangling symlink as a file",
			tree:    fsTree{links: map[string]string{"data/conf": outsidePlaceholder + "/conf"}},
			dest:    "/data/conf",
			wantErr: unix.EEXIST,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tmp := t.TempDir()
			rootDir := filepath.Join(tmp, "root")
			outside := filepath.Join(tmp, "outside")
			err := os.Mkdir(rootDir, 0o755)
			require.NoError(t, err)
			err = os.Mkdir(outside, 0o755)
			require.NoError(t, err)
			tc.tree.create(t, rootDir, outside)
			before := listTree(t, tmp)
			root := openTestRoot(t, rootDir)

			f, err := openMountpoint(root, tc.dest, tc.isDir)
			assert.Equal(t, []string{"."}, listTree(t, outside), "a file was created outside the root")
			if tc.wantErr != nil {
				assert.ErrorIs(t, err, tc.wantErr)
				assert.Equal(t, before, listTree(t, tmp), "a refused mount point left a trace")
				return
			}
			require.NoError(t, err)
			defer f.Close()

			want := filepath.Join(rootDir, strings.ReplaceAll(tc.want, outsidePlaceholder, outside))
			assert.Equal(t, want, fdPath(t, f))
			fi, err := f.Stat()
			require.NoError(t, err)
			assert.Equal(t, tc.isDir, fi.IsDir())
		})
	}
}

// checkNotRootfs refuses every path to the root and nothing else.
func TestCheckNotRootfs(t *testing.T) {
	t.Parallel()

	rootDir := t.TempDir()
	tree := fsTree{
		dirs:  []string{"data"},
		files: []string{"conf"},
		links: map[string]string{"rootlink": "/", "uplink": "../..", "datalink": "data"},
	}
	tree.create(t, rootDir, "")
	root := openTestRoot(t, rootDir)
	rootFi, err := root.Stat()
	require.NoError(t, err)

	tests := []struct {
		name        string
		path        string
		wantRefused bool
	}{
		{name: "root", path: ".", wantRefused: true},
		{name: "symlink to the root", path: "rootlink", wantRefused: true},
		{name: "symlink above the root", path: "uplink", wantRefused: true},
		{name: "directory", path: "data"},
		{name: "symlink to a directory", path: "datalink"},
		{name: "file", path: "conf"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f, err := pathrs.OpenatInRoot(root, tc.path)
			require.NoError(t, err)
			defer f.Close()

			err = checkNotRootfs(rootFi, f)
			if tc.wantRefused {
				assert.ErrorContains(t, err, "the mount point is the container's rootfs")
				return
			}
			assert.NoError(t, err)
		})
	}
}

// rootTestSuffix ends the name of each test that needs root. make
// unittest_root selects the tests by the suffix.
const rootTestSuffix = "AsRoot"

// requireRoot skips a test without root. The test fails when its name lacks
// rootTestSuffix.
func requireRoot(t *testing.T) {
	t.Helper()

	name, _, _ := strings.Cut(t.Name(), "/")
	if !strings.HasSuffix(name, rootTestSuffix) {
		t.Fatalf("%s needs root, so its name must end with %s", name, rootTestSuffix)
	}
	if os.Geteuid() != 0 {
		t.Skip("needs root, see make unittest_root")
	}
}

// enterMountNamespace moves a test to a new mount namespace with private
// mounts. The test skips without root. The goroutine of the test stays locked
// to its thread. Go ends the thread with the test, and the namespace ends with
// the thread.
func enterMountNamespace(t *testing.T) {
	t.Helper()

	requireRoot(t)
	runtime.LockOSThread()
	err := unix.Unshare(unix.CLONE_NEWNS)
	require.NoError(t, err)
	err = unix.Mount("", "/", "", unix.MS_REC|unix.MS_PRIVATE, "")
	require.NoError(t, err)
}

// mountedTempDir creates a temporary directory with a mount of its own. The
// cleanup detaches the mount and every mount below. The directory can then be
// removed.
func mountedTempDir(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	err := unix.Mount(dir, dir, "", unix.MS_BIND, "")
	require.NoError(t, err)
	t.Cleanup(func() { _ = unix.Unmount(dir, unix.MNT_DETACH) })

	return dir
}

// mountsUnder lists the mount points under dir, in the mount namespace of the
// thread. The mount points are relative to dir, and dir itself is left out.
func mountsUnder(t *testing.T, dir string) []string {
	t.Helper()

	infos, err := mountinfo.GetMounts(mountinfo.PrefixFilter(dir))
	require.NoError(t, err)
	var paths []string
	for _, info := range infos {
		rel, err := filepath.Rel(dir, info.Mountpoint)
		require.NoError(t, err)
		if rel != "." {
			paths = append(paths, rel)
		}
	}

	return paths
}

// propagationOf returns the propagation of the mount at path, in the mount
// namespace of the thread: "shared", "slave", "unbindable" or "private".
func propagationOf(t *testing.T, path string) string {
	t.Helper()

	infos, err := mountinfo.GetMounts(mountinfo.SingleEntryFilter(path))
	require.NoError(t, err)
	require.NotEmpty(t, infos, "%s is not a mount point", path)
	optional := infos[0].Optional
	for _, kind := range []string{"shared", "unbindable"} {
		if strings.HasPrefix(optional, kind) {
			return kind
		}
	}
	if strings.HasPrefix(optional, "master") {
		return "slave"
	}

	return "private"
}

// stagedTestMount is a bind mount for TestPlaceStagedMountsAsRoot. The source
// is a directory with tree, or a file with its base name as content.
type stagedTestMount struct {
	dest    string
	tree    fsTree
	file    bool
	options []string
}

// placeStagedMounts places each staged bind mount inside the container's
// rootfs. The monitor directory gets nothing. Each bind mount keeps its order
// and its flags, and gets its propagation after the move.
func TestPlaceStagedMountsAsRoot(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		image   fsTree
		mounts  []stagedTestMount
		wantErr string
		// The paths are relative to the monitor rootfs. wantMounts omits
		// the mounts of the rootfs and of /tmp.
		wantMounts   []string
		wantFiles    []string
		wantAbsent   []string
		wantReadOnly []string
		// wantPropagation maps a mount point to its propagation.
		wantPropagation map[string]string
	}{
		{
			name: "mount under a mount",
			mounts: []stagedTestMount{
				{dest: "/data"},
				{dest: "/data/sub", tree: fsTree{files: []string{"inner"}}},
			},
			wantMounts: []string{"cntrRootfs/data", "cntrRootfs/data/sub"},
			wantFiles:  []string{"cntrRootfs/data/sub/inner"},
		},
		{
			name:  "mount under a symlink to a directory of the monitor",
			image: fsTree{dirs: []string{"monitor"}},
			mounts: []stagedTestMount{
				{dest: "/data", tree: fsTree{links: map[string]string{"sub": "/monitor"}}},
				{dest: "/data/sub", tree: fsTree{files: []string{"inner"}}},
			},
			wantMounts: []string{"cntrRootfs/data", "cntrRootfs/monitor"},
			wantFiles:  []string{"cntrRootfs/monitor/inner"},
		},
		{
			name:  "mount under a symlink above the root",
			image: fsTree{dirs: []string{"monitor"}},
			mounts: []stagedTestMount{
				{dest: "/data", tree: fsTree{links: map[string]string{"sub": "../../../../../../monitor"}}},
				{dest: "/data/sub", tree: fsTree{files: []string{"inner"}}},
			},
			wantMounts: []string{"cntrRootfs/data", "cntrRootfs/monitor"},
			wantFiles:  []string{"cntrRootfs/monitor/inner"},
		},
		{
			name: "mount under a symlink to a directory that the image lacks",
			mounts: []stagedTestMount{
				{dest: "/data", tree: fsTree{links: map[string]string{"sub": "/monitor"}}},
				{dest: "/data/sub"},
			},
			wantErr:    "not a directory",
			wantMounts: []string{"cntrRootfs/data", ".urunc_staged", ".urunc_staged/1"},
		},
		{
			name: "mount under a symlink to the root",
			mounts: []stagedTestMount{
				{dest: "/data", tree: fsTree{links: map[string]string{"sub": "/"}}},
				{dest: "/data/sub"},
			},
			wantErr:    "the mount point is the container's rootfs",
			wantMounts: []string{"cntrRootfs/data", ".urunc_staged", ".urunc_staged/1"},
		},
		{
			name: "file mount under a mount",
			mounts: []stagedTestMount{
				{dest: "/data"},
				{dest: "/data/conf", file: true},
			},
			wantMounts: []string{"cntrRootfs/data", "cntrRootfs/data/conf"},
			wantFiles:  []string{"cntrRootfs/data/conf"},
		},
		{
			name: "same destination twice",
			mounts: []stagedTestMount{
				{dest: "/data", tree: fsTree{files: []string{"first"}}},
				{dest: "/data", tree: fsTree{files: []string{"second"}}},
			},
			wantMounts: []string{"cntrRootfs/data", "cntrRootfs/data"},
			wantFiles:  []string{"cntrRootfs/data/second"},
			wantAbsent: []string{"cntrRootfs/data/first"},
		},
		{
			name: "read-only mount under a mount",
			mounts: []stagedTestMount{
				{dest: "/data"},
				{dest: "/data/sub", options: []string{"ro"}},
			},
			wantMounts:   []string{"cntrRootfs/data", "cntrRootfs/data/sub"},
			wantReadOnly: []string{"cntrRootfs/data/sub"},
		},
		{
			// The move under a shared mount makes the moved mount
			// shared. The option of the mount applies after the move.
			name: "private mount under a shared mount",
			mounts: []stagedTestMount{
				{dest: "/data", options: []string{"rshared"}},
				{dest: "/data/sub", options: []string{"rprivate"}},
			},
			wantMounts:      []string{"cntrRootfs/data", "cntrRootfs/data/sub"},
			wantPropagation: map[string]string{"cntrRootfs/data": "shared", "cntrRootfs/data/sub": "private"},
		},
		{
			// An unbindable mount can not move under a shared mount.
			name: "unbindable mount under a shared mount",
			mounts: []stagedTestMount{
				{dest: "/data", options: []string{"rshared"}},
				{dest: "/data/sub", options: []string{"unbindable"}},
			},
			wantMounts:      []string{"cntrRootfs/data", "cntrRootfs/data/sub"},
			wantPropagation: map[string]string{"cntrRootfs/data": "shared", "cntrRootfs/data/sub": "unbindable"},
		},
		{
			// Without an option, a mount under a shared mount is shared,
			// with or without staging.
			name: "mount without propagation under a shared mount",
			mounts: []stagedTestMount{
				{dest: "/data", options: []string{"rshared"}},
				{dest: "/data/sub"},
			},
			wantMounts:      []string{"cntrRootfs/data", "cntrRootfs/data/sub"},
			wantPropagation: map[string]string{"cntrRootfs/data": "shared", "cntrRootfs/data/sub": "shared"},
		},
		{
			name: "shared mount under a private mount",
			mounts: []stagedTestMount{
				{dest: "/data", options: []string{"rprivate"}},
				{dest: "/data/sub", options: []string{"rshared"}},
			},
			wantMounts:      []string{"cntrRootfs/data", "cntrRootfs/data/sub"},
			wantPropagation: map[string]string{"cntrRootfs/data": "private", "cntrRootfs/data/sub": "shared"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			enterMountNamespace(t)

			tmp := mountedTempDir(t)
			image := filepath.Join(tmp, "image")
			monRootfs := filepath.Join(tmp, "monRootfs")
			monitorDir := filepath.Join(monRootfs, "monitor")
			err := os.Mkdir(image, 0o755)
			require.NoError(t, err)
			err = os.MkdirAll(monitorDir, 0o755)
			require.NoError(t, err)
			tc.image.create(t, image, "")

			var specMounts []specs.Mount
			for i, v := range tc.mounts {
				src := filepath.Join(tmp, "source"+strconv.Itoa(i), filepath.Base(v.dest))
				err = os.MkdirAll(filepath.Dir(src), 0o755)
				require.NoError(t, err)
				if v.file {
					err = os.WriteFile(src, []byte(filepath.Base(src)), 0o600)
				} else {
					err = os.Mkdir(src, 0o755)
				}
				require.NoError(t, err)
				v.tree.create(t, src, "")
				specMounts = append(specMounts, specs.Mount{
					Type:        "bind",
					Source:      src,
					Destination: v.dest,
					Options:     append([]string{"rbind"}, v.options...),
				})
			}
			s := sharedfsRootfs{mountedPath: image, sfsType: "9pfs", mounts: specMounts}
			mounts, dests, err := s.getMounts()
			require.NoError(t, err)
			require.NotNil(t, dests)
			err = applyMounts(monRootfs, mounts)
			require.NoError(t, err)

			err = placeStagedMounts(monRootfs, dests)
			if tc.wantErr != "" {
				assert.ErrorContains(t, err, tc.wantErr)
			} else {
				require.NoError(t, err)
				assert.NoDirExists(t, filepath.Join(monRootfs, mountStagingPath))
			}
			assert.ElementsMatch(t, slices.Concat([]string{"cntrRootfs", "tmp"}, tc.wantMounts), mountsUnder(t, monRootfs))
			assert.Equal(t, []string{"."}, listTree(t, monitorDir), "a mount reached the monitor")
			for _, f := range tc.wantFiles {
				content, err := os.ReadFile(filepath.Join(monRootfs, f))
				require.NoError(t, err)
				assert.Equal(t, filepath.Base(f), string(content))
			}
			for _, f := range tc.wantAbsent {
				assert.NoFileExists(t, filepath.Join(monRootfs, f))
			}
			for _, d := range tc.wantReadOnly {
				err = os.WriteFile(filepath.Join(monRootfs, d, "new"), nil, 0o600)
				assert.ErrorIs(t, err, unix.EROFS)
			}
			for d, want := range tc.wantPropagation {
				assert.Equal(t, want, propagationOf(t, filepath.Join(monRootfs, d)), d)
			}
		})
	}
}

// TestPlaceMountsArgs checks that parsePlaceMountsArgs reads back what
// placeMountsArgs builds, and that malformed arguments fail.
func TestPlaceMountsArgs(t *testing.T) {
	t.Parallel()

	mounts := []StagedMount{
		{Destination: "/data", Propagation: []string{"rshared"}},
		{Destination: "/data/a,b"},
		{Destination: "/data/sub", Propagation: []string{"rslave", "unbindable"}},
	}
	args := placeMountsArgs("/mon", mounts)
	assert.Equal(t, []string{"/mon", "rshared", "/data", "", "/data/a,b", "rslave,unbindable", "/data/sub"}, args)
	monRootfs, got, err := parsePlaceMountsArgs(args)
	require.NoError(t, err)
	assert.Equal(t, "/mon", monRootfs)
	assert.Equal(t, mounts, got)

	for _, bad := range [][]string{nil, {"/mon"}, {"/mon", "rshared"}, {"/mon", "", "/data", "rshared"}} {
		_, _, err = parsePlaceMountsArgs(bad)
		assert.ErrorContains(t, err, "two arguments per mount", "arguments %q", bad)
		err = PlaceMountsHook(bad)
		assert.ErrorContains(t, err, "two arguments per mount", "arguments %q", bad)
	}
}

// TestSetPropagationUnknownOption checks that setPropagation refuses an
// option that is not a propagation option, before any mount call.
func TestSetPropagationUnknownOption(t *testing.T) {
	t.Parallel()

	f, err := os.Open(t.TempDir())
	require.NoError(t, err)
	defer f.Close()

	err = setPropagation(f, []string{"ro"})
	assert.ErrorContains(t, err, "not supported")
}

// TestPlaceStagedMountsRelativeRootfs checks that placeStagedMounts refuses a
// monitor rootfs that is not absolute, before any lookup.
func TestPlaceStagedMountsRelativeRootfs(t *testing.T) {
	t.Parallel()

	for _, monRootfs := range []string{"", ".", "monRootfs", "../monRootfs"} {
		err := placeStagedMounts(monRootfs, []StagedMount{{Destination: "/data"}})
		assert.ErrorContains(t, err, "not an absolute path", "monRootfs %q", monRootfs)
	}
}

// TestPlaceStagedMountsLeftoverAsRoot checks that placeStagedMounts fails when
// a staged mount has no destination. The staged mount stays on the staging
// tmpfs, and the unmount of the tmpfs fails.
func TestPlaceStagedMountsLeftoverAsRoot(t *testing.T) {
	t.Parallel()
	enterMountNamespace(t)

	tmp := mountedTempDir(t)
	image := filepath.Join(tmp, "image")
	monRootfs := filepath.Join(tmp, "monRootfs")
	var specMounts []specs.Mount
	for _, dest := range []string{"/data", "/data/sub"} {
		src := filepath.Join(tmp, "source", dest)
		err := os.MkdirAll(src, 0o755)
		require.NoError(t, err)
		specMounts = append(specMounts, specs.Mount{
			Type:        "bind",
			Source:      src,
			Destination: dest,
			Options:     []string{"rbind"},
		})
	}
	err := os.Mkdir(image, 0o755)
	require.NoError(t, err)
	err = os.Mkdir(monRootfs, 0o755)
	require.NoError(t, err)
	s := sharedfsRootfs{mountedPath: image, sfsType: "9pfs", mounts: specMounts}
	mounts, dests, err := s.getMounts()
	require.NoError(t, err)
	require.Len(t, dests, 2)
	err = applyMounts(monRootfs, mounts)
	require.NoError(t, err)

	err = placeStagedMounts(monRootfs, dests[:1])
	assert.ErrorIs(t, err, unix.EBUSY)
	assert.Contains(t, mountsUnder(t, monRootfs), stagedMountPath(1)[1:])
}

// TestPlaceStagedMountsRootfsInSourceAsRoot checks a recursive bind mount
// whose source holds the monitor rootfs. The recursive bind must not copy the
// unbindable staging tmpfs. A copy would keep the staging directory busy, and
// placeStagedMounts would fail to remove the directory.
func TestPlaceStagedMountsRootfsInSourceAsRoot(t *testing.T) {
	t.Parallel()
	enterMountNamespace(t)

	tmp := mountedTempDir(t)
	image := filepath.Join(tmp, "image")
	monRootfs := filepath.Join(tmp, "monRootfs")
	data := filepath.Join(tmp, "source", "data")
	sub := filepath.Join(tmp, "source", "sub")
	for _, dir := range []string{image, monRootfs, data, sub} {
		err := os.MkdirAll(dir, 0o755)
		require.NoError(t, err)
	}
	// The nested mount turns the staging on. The staging tmpfs holds the
	// first two mounts when the last mount binds tmp.
	specMounts := []specs.Mount{
		{Type: "bind", Source: data, Destination: "/data", Options: []string{"rbind"}},
		{Type: "bind", Source: sub, Destination: "/data/sub", Options: []string{"rbind"}},
		{Type: "bind", Source: tmp, Destination: "/host", Options: []string{"rbind"}},
	}
	s := sharedfsRootfs{mountedPath: image, sfsType: "9pfs", mounts: specMounts}
	mounts, dests, err := s.getMounts()
	require.NoError(t, err)
	require.Len(t, dests, 3)
	err = applyMounts(monRootfs, mounts)
	require.NoError(t, err)

	err = placeStagedMounts(monRootfs, dests)
	require.NoError(t, err)
	assert.NoDirExists(t, filepath.Join(monRootfs, mountStagingPath))
	placed := mountsUnder(t, monRootfs)
	assert.Contains(t, placed, "cntrRootfs/host")
	for _, mountpoint := range placed {
		assert.NotContains(t, mountpoint, mountStagingPath[1:])
	}
}

// Both ways to move a mount act on the fds. The mount lands on the opened
// mount point, also after a rename of the mount point.
func TestMoveMountAsRoot(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		move func(src *os.File, dst *os.File) error
	}{
		{name: "move_mount", move: moveMount},
		{name: "MS_MOVE", move: moveMountByProcfs},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			enterMountNamespace(t)

			tmp := mountedTempDir(t)
			for _, d := range []string{"src", "dst", "elsewhere"} {
				err := os.Mkdir(filepath.Join(tmp, d), 0o755)
				require.NoError(t, err)
			}
			err := unix.Mount("tmpfs", filepath.Join(tmp, "src"), "tmpfs", 0, "")
			require.NoError(t, err)
			err = os.WriteFile(filepath.Join(tmp, "src", "marker"), []byte("marker"), 0o600)
			require.NoError(t, err)
			src, err := os.OpenFile(filepath.Join(tmp, "src"), unix.O_PATH|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
			require.NoError(t, err)
			defer src.Close()
			dst, err := os.OpenFile(filepath.Join(tmp, "dst"), unix.O_PATH|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
			require.NoError(t, err)
			defer dst.Close()

			err = os.Rename(filepath.Join(tmp, "dst"), filepath.Join(tmp, "renamed"))
			require.NoError(t, err)
			err = os.Symlink(filepath.Join(tmp, "elsewhere"), filepath.Join(tmp, "dst"))
			require.NoError(t, err)

			err = tc.move(src, dst)
			require.NoError(t, err)
			assert.Equal(t, []string{"renamed"}, mountsUnder(t, tmp))
			assert.FileExists(t, filepath.Join(tmp, "renamed", "marker"))
			assert.Equal(t, []string{"."}, listTree(t, filepath.Join(tmp, "elsewhere")))
		})
	}
}
