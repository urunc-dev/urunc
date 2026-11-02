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

package initrd

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/cavaliergopher/cpio"
	"github.com/opencontainers/runtime-spec/specs-go"
	"github.com/stretchr/testify/require"
	"github.com/urunc-dev/urunc/pkg/unikontainers/internal/confinedfd"
	"golang.org/x/sys/unix"
)

func TestMergeFileMountsIntoInitrd(t *testing.T) {
	dir := t.TempDir()
	initrdPath := filepath.Join(dir, "initrd.cpio")
	writeArchive(t, initrdPath, []archiveEntry{
		{name: "./etc", inode: 42, links: 2, mode: cpio.TypeDir | 0o755},
		{name: "./etc/original", inode: 43, links: 1, mode: cpio.TypeReg | 0o644, content: "old"},
	})
	require.NoError(t, os.Chmod(initrdPath, 0o640))
	original := readFile(t, initrdPath)
	originalTrailer := bytes.Index(original, []byte("TRAILER!!!\x00")) - 110
	require.GreaterOrEqual(t, originalTrailer, 0)

	configSource := writeSource(t, dir, "config", "mounted config")
	replacementSource := writeSource(t, dir, "replacement", "new")
	mounts := []specs.Mount{
		{Type: "bind", Source: configSource, Destination: "/etc/app/config"},
		{Type: "bind", Source: replacementSource, Destination: "/etc/original"},
	}

	require.NoError(t, MergeFileMountsIntoInitrd(dir, "initrd.cpio", mounts))

	updated := readFile(t, initrdPath)
	require.Equal(t, original[:originalTrailer], updated[:originalTrailer], "existing records changed")
	require.Equal(t, 1, bytes.Count(updated, []byte("TRAILER!!!\x00")))

	entries := readArchive(t, initrdPath)
	require.Equal(t, 1, countName(entries, "./etc"), "existing parent was duplicated")
	require.Equal(t, 1, countName(entries, "./etc/app"), "missing parent was not added once")
	require.Equal(t, "mounted config", lastContent(entries, "./etc/app/config"))
	require.Equal(t, 2, countName(entries, "./etc/original"))
	require.Equal(t, "new", lastContent(entries, "./etc/original"))

	info, err := os.Stat(initrdPath)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o640), info.Mode().Perm())
	requireOnlyFiles(t, dir, "initrd.cpio", "config", "replacement")
}

func TestMergeFileMountsIntoInitrdCanonicalizesExistingNames(t *testing.T) {
	dir := t.TempDir()
	initrdPath := filepath.Join(dir, "initrd.cpio")
	writeArchive(t, initrdPath, []archiveEntry{
		{name: "etc", inode: 42, links: 2, mode: cpio.TypeDir | 0o755},
		{name: "etc/original", inode: 43, links: 1, mode: cpio.TypeReg | 0o644, content: "old"},
	})
	original := readFile(t, initrdPath)
	originalTrailer := bytes.Index(original, []byte("TRAILER!!!\x00")) - 110
	require.GreaterOrEqual(t, originalTrailer, 0)

	configSource := writeSource(t, dir, "config", "mounted config")
	replacementSource := writeSource(t, dir, "replacement", "new")
	require.NoError(t, MergeFileMountsIntoInitrd(dir, "initrd.cpio", []specs.Mount{
		{Type: "bind", Source: configSource, Destination: "/etc/app/config"},
		{Type: "bind", Source: replacementSource, Destination: "/etc/original"},
	}))

	updated := readFile(t, initrdPath)
	require.Equal(t, original[:originalTrailer], updated[:originalTrailer], "existing records changed")

	entries := readArchive(t, initrdPath)
	require.Equal(t, 1, countName(entries, "etc"), "existing parent changed")
	require.Zero(t, countName(entries, "./etc"), "equivalent parent was duplicated")
	require.Equal(t, 1, countName(entries, "./etc/app"), "missing parent was not added once")
	require.Equal(t, "mounted config", lastContent(entries, "./etc/app/config"))
	require.Equal(t, "old", lastContent(entries, "etc/original"), "existing file changed")
	require.Equal(t, 1, countName(entries, "./etc/original"), "replacement was not emitted")
	require.Equal(t, "new", lastContent(entries, "./etc/original"))
	require.Equal(t, "new", lastContentAtLookupPath(entries, "etc/original"),
		"mounted file did not replace the equivalent existing path")
}

func TestAddMissingParentsWalksTopDownAndTerminatesAtRoot(t *testing.T) {
	for _, lookupName := range []string{"etc/app/config", "/etc/app/config"} {
		t.Run(lookupName, func(t *testing.T) {
			initrdPath := filepath.Join(t.TempDir(), "initrd.cpio")
			archive, err := os.Create(initrdPath)
			require.NoError(t, err)
			w := cpio.NewWriter(archive)

			require.NoError(t, addMissingParents(w, lookupName, make(map[string]cpio.FileMode), newInodeAllocator()))
			require.NoError(t, w.Close())
			require.NoError(t, archive.Close())

			entries := readArchive(t, initrdPath)
			require.Len(t, entries, 2)
			require.Equal(t, "./etc", entries[0].name)
			require.Equal(t, "./etc/app", entries[1].name)
			require.Equal(t, 2, entries[0].links)
			require.Equal(t, 2, entries[1].links)
		})
	}
}

func TestMergeFileMountsIntoInitrdAssignsUnusedInodes(t *testing.T) {
	dir := t.TempDir()
	initrdPath := filepath.Join(dir, "initrd.cpio")
	writeArchive(t, initrdPath, []archiveEntry{
		{name: "./existing-one", inode: 1, links: 2, mode: cpio.TypeDir | 0o755},
		{name: "./existing-two", inode: 2, links: 2, mode: cpio.TypeDir | 0o755},
	})
	source := writeSource(t, dir, "mounted", "new")

	require.NoError(t, MergeFileMountsIntoInitrd(dir, "initrd.cpio", []specs.Mount{
		{Type: "bind", Source: source, Destination: "/new/child/file"},
	}))

	existingInodes := map[int64]struct{}{1: {}, 2: {}}
	insertedNames := map[string]struct{}{
		"./new":            {},
		"./new/child":      {},
		"./new/child/file": {},
	}
	insertedInodes := make(map[int64]string)
	for _, entry := range readArchive(t, initrdPath) {
		if _, inserted := insertedNames[entry.name]; !inserted {
			continue
		}
		require.NotZero(t, entry.inode)
		require.NotContains(t, existingInodes, entry.inode,
			"inserted entry %s reused an existing inode", entry.name)
		require.NotContains(t, insertedInodes, entry.inode,
			"inserted entries %s and %s share an inode", insertedInodes[entry.inode], entry.name)
		insertedInodes[entry.inode] = entry.name
	}
	require.Len(t, insertedInodes, len(insertedNames))
}

func TestCopyFileMountsToInitrdStillAppendsArchive(t *testing.T) {
	dir := t.TempDir()
	initrdPath := filepath.Join(dir, "initrd.cpio")
	writeArchive(t, initrdPath, []archiveEntry{{name: "./original", mode: cpio.TypeReg | 0o644, content: "old"}})
	original := readFile(t, initrdPath)
	source := writeSource(t, dir, "mounted", "new")

	require.NoError(t, CopyFileMountsToInitrd(dir, "initrd.cpio", []specs.Mount{
		{Type: "bind", Source: source, Destination: "/mounted"},
	}))

	updated := readFile(t, initrdPath)
	require.Equal(t, original, updated[:len(original)])
	require.Equal(t, 2, bytes.Count(updated, []byte("TRAILER!!!\x00")))
	require.Equal(t, 0, countName(readArchive(t, initrdPath), "/mounted"), "first member unexpectedly exposed appended entry")
}

// A bind source that is not a regular file has no content and gets no record.
// A FIFO fails at once instead of blocking the open.
func TestCopyFileToInitrdSkipsNonRegularSource(t *testing.T) {
	dir := t.TempDir()
	fifo := filepath.Join(dir, "fifo")
	require.NoError(t, unix.Mkfifo(fifo, 0o600))

	var buf bytes.Buffer
	w := cpio.NewWriter(&buf)
	for _, src := range []string{fifo, "/dev/null", dir} {
		require.NoError(t, CopyFileToInitrd(w, src, "/dest"), src)
	}
	require.Zero(t, buf.Len())
}

func TestMergeFileMountsIntoInitrdWithoutRegularBindMountsDoesNotRewrite(t *testing.T) {
	dir := t.TempDir()
	initrdPath := filepath.Join(dir, "initrd.cpio")
	writeArchive(t, initrdPath, []archiveEntry{{name: "./original", mode: cpio.TypeReg | 0o644, content: "old"}})
	original := readFile(t, initrdPath)
	originalInfo, err := os.Stat(initrdPath)
	require.NoError(t, err)

	require.NoError(t, MergeFileMountsIntoInitrd(dir, "initrd.cpio", []specs.Mount{
		{Type: "bind", Source: dir, Destination: "/directory"},
	}))

	require.Equal(t, original, readFile(t, initrdPath))
	updatedInfo, err := os.Stat(initrdPath)
	require.NoError(t, err)
	require.True(t, os.SameFile(originalInfo, updatedInfo), "initrd was replaced")
}

func TestMergeFileMountsIntoInitrdParseFailureDoesNotMutateOriginal(t *testing.T) {
	dir := t.TempDir()
	initrdPath := filepath.Join(dir, "initrd.cpio")
	require.NoError(t, os.WriteFile(initrdPath, []byte("not a cpio archive"), 0o600))
	original := readFile(t, initrdPath)
	originalInfo, err := os.Stat(initrdPath)
	require.NoError(t, err)
	source := writeSource(t, dir, "mounted", "new")

	err = MergeFileMountsIntoInitrd(dir, "initrd.cpio", []specs.Mount{
		{Type: "bind", Source: source, Destination: "/mounted"},
	})

	require.Error(t, err)
	require.Equal(t, original, readFile(t, initrdPath))
	updatedInfo, err := os.Stat(initrdPath)
	require.NoError(t, err)
	require.True(t, os.SameFile(originalInfo, updatedInfo), "initrd was replaced")
}

func TestMergeFileMountsIntoInitrdInvalidTrailerDoesNotMutateOriginal(t *testing.T) {
	tests := map[string]func(archive []byte, trailerOffset int) []byte{
		"missing trailer": func(archive []byte, trailerOffset int) []byte {
			return archive[:trailerOffset]
		},
		"empty initrd": func(_ []byte, _ int) []byte {
			return nil
		},
		"truncated trailer": func(archive []byte, trailerOffset int) []byte {
			return archive[:trailerOffset+newcHeaderSize+len(trailerName)/2]
		},
		"non-zero trailer size": func(archive []byte, trailerOffset int) []byte {
			copy(archive[trailerOffset+54:trailerOffset+62], "00000001")
			return archive
		},
		"invalid trailer name field": func(archive []byte, trailerOffset int) []byte {
			archive[trailerOffset+newcHeaderSize+len(trailerName)] = 'X'
			return archive
		},
	}

	for name, corruptArchive := range tests {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			initrdPath := filepath.Join(dir, "initrd.cpio")
			writeArchive(t, initrdPath, []archiveEntry{
				{name: "./original", mode: cpio.TypeReg | 0o644, content: "old"},
			})
			archive := readFile(t, initrdPath)
			trailerOffset := bytes.Index(archive, []byte(trailerName+"\x00")) - newcHeaderSize
			require.GreaterOrEqual(t, trailerOffset, 0)
			require.NoError(t, os.WriteFile(initrdPath, corruptArchive(archive, trailerOffset), 0o600))

			original := readFile(t, initrdPath)
			originalInfo, err := os.Stat(initrdPath)
			require.NoError(t, err)
			source := writeSource(t, dir, "mounted", "new")

			err = MergeFileMountsIntoInitrd(dir, "initrd.cpio", []specs.Mount{
				{Type: "bind", Source: source, Destination: "/mounted"},
			})

			require.Error(t, err)
			require.Equal(t, original, readFile(t, initrdPath))
			updatedInfo, err := os.Stat(initrdPath)
			require.NoError(t, err)
			require.True(t, os.SameFile(originalInfo, updatedInfo), "initrd was replaced")
		})
	}
}

func TestMergeFileMountsIntoInitrdFailedMergeKeepsOriginal(t *testing.T) {
	dir := t.TempDir()
	initrdPath := filepath.Join(dir, "initrd.cpio")
	writeArchive(t, initrdPath, []archiveEntry{
		{name: "./original", mode: cpio.TypeReg | 0o644, content: "old"},
	})
	original := readFile(t, initrdPath)
	originalInfo, err := os.Stat(initrdPath)
	require.NoError(t, err)
	source := writeSource(t, dir, "mounted", "new")

	// The first mount is written before the second one fails.
	err = MergeFileMountsIntoInitrd(dir, "initrd.cpio", []specs.Mount{
		{Type: "bind", Source: source, Destination: "/mounted"},
		{Type: "bind", Source: source, Destination: "relative"},
	})

	require.ErrorContains(t, err, "is not absolute")
	require.Equal(t, original, readFile(t, initrdPath))
	updatedInfo, err := os.Stat(initrdPath)
	require.NoError(t, err)
	require.True(t, os.SameFile(originalInfo, updatedInfo), "initrd was replaced")
	requireOnlyFiles(t, dir, "initrd.cpio", "mounted")

	// Restarting the same container merges again from the intact initrd.
	require.NoError(t, MergeFileMountsIntoInitrd(dir, "initrd.cpio", []specs.Mount{
		{Type: "bind", Source: source, Destination: "/mounted"},
	}))
	require.Equal(t, "new", lastContent(readArchive(t, initrdPath), "./mounted"))
}

func TestMergeFileMountsIntoInitrdRejectsConflictingDestinations(t *testing.T) {
	directory := func(name string) archiveEntry {
		return archiveEntry{name: name, mode: cpio.TypeDir | 0o755}
	}
	file := func(name string) archiveEntry {
		return archiveEntry{name: name, mode: cpio.TypeReg | 0o644, content: "old"}
	}

	tests := map[string]struct {
		archive      []archiveEntry
		destinations []string
		wantErr      string
	}{
		"parent is a regular file": {
			archive:      []archiveEntry{directory("./a"), file("./a/b")},
			destinations: []string{"/a/b/c"},
			wantErr:      "a/b is not a directory",
		},
		"parent spelled without the dot prefix is a regular file": {
			archive:      []archiveEntry{directory("a"), file("a/b")},
			destinations: []string{"/a/b/c"},
			wantErr:      "a/b is not a directory",
		},
		"destination is a directory": {
			archive:      []archiveEntry{directory("./a"), directory("./a/b"), file("./a/b/c")},
			destinations: []string{"/a/b"},
			wantErr:      "a/b is a directory",
		},
		"earlier mount is a parent of a later mount": {
			archive:      []archiveEntry{file("./original")},
			destinations: []string{"/a/b", "/a/b/c"},
			wantErr:      "a/b is not a directory",
		},
		"later mount replaces a parent added for an earlier mount": {
			archive:      []archiveEntry{file("./original")},
			destinations: []string{"/a/b/c", "/a/b"},
			wantErr:      "a/b is a directory",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			initrdPath := filepath.Join(dir, "initrd.cpio")
			writeArchive(t, initrdPath, tt.archive)
			original := readFile(t, initrdPath)
			source := writeSource(t, dir, "mounted", "new")

			var mounts []specs.Mount
			for _, destination := range tt.destinations {
				mounts = append(mounts, specs.Mount{Type: "bind", Source: source, Destination: destination})
			}
			err := MergeFileMountsIntoInitrd(dir, "initrd.cpio", mounts)

			require.ErrorContains(t, err, tt.wantErr)
			require.Equal(t, original, readFile(t, initrdPath))
			requireOnlyFiles(t, dir, "initrd.cpio", "mounted")
		})
	}
}

func TestMergeFileMountsIntoInitrdAcceptsSymlinkParent(t *testing.T) {
	dir := t.TempDir()
	initrdPath := filepath.Join(dir, "initrd.cpio")
	writeArchive(t, initrdPath, []archiveEntry{
		{name: "./real", mode: cpio.TypeDir | 0o755},
		{name: "./link", mode: cpio.TypeSymlink | 0o777, content: "real"},
	})
	source := writeSource(t, dir, "mounted", "new")

	require.NoError(t, MergeFileMountsIntoInitrd(dir, "initrd.cpio", []specs.Mount{
		{Type: "bind", Source: source, Destination: "/link/mounted"},
	}))

	require.Equal(t, "new", lastContent(readArchive(t, initrdPath), "./link/mounted"))
}

// The merge replaces the file behind a symlink, and the symlink stays.
func TestMergeFileMountsIntoInitrdReplacesFileBehindSymlink(t *testing.T) {
	rootfs := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(rootfs, "boot"), 0o755))
	require.NoError(t, os.Mkdir(filepath.Join(rootfs, "unikernel"), 0o755))
	writeArchive(t, filepath.Join(rootfs, "boot/initrd.cpio"), []archiveEntry{
		{name: "./original", mode: cpio.TypeReg | 0o644, content: "old"},
	})
	link := filepath.Join(rootfs, "unikernel/initrd")
	require.NoError(t, os.Symlink("/boot/initrd.cpio", link))
	source := writeSource(t, t.TempDir(), "mounted", "new")

	require.NoError(t, MergeFileMountsIntoInitrd(rootfs, "/unikernel/initrd", []specs.Mount{
		{Type: "bind", Source: source, Destination: "/mounted"},
	}))

	require.Equal(t, "new", lastContent(readArchive(t, filepath.Join(rootfs, "boot/initrd.cpio")), "./mounted"))
	target, err := os.Readlink(link)
	require.NoError(t, err)
	require.Equal(t, "/boot/initrd.cpio", target)
	requireOnlyFiles(t, filepath.Join(rootfs, "boot"), "initrd.cpio")
	requireOnlyFiles(t, filepath.Join(rootfs, "unikernel"), "initrd")
}

// A symlink in the parent directories resolves inside the rootfs, for the
// temporary file and the rename too.
func TestMergeFileMountsIntoInitrdParentStaysInsideRootfs(t *testing.T) {
	outside := t.TempDir()
	rootfs := t.TempDir()
	inside := filepath.Join(rootfs, outside)
	require.NoError(t, os.MkdirAll(inside, 0o755))
	for _, dir := range []string{outside, inside} {
		writeArchive(t, filepath.Join(dir, "initrd.cpio"), []archiveEntry{
			{name: "./original", mode: cpio.TypeReg | 0o644, content: "old"},
		})
	}
	require.NoError(t, os.Symlink(outside, filepath.Join(rootfs, "boot")))
	original := readFile(t, filepath.Join(outside, "initrd.cpio"))
	source := writeSource(t, t.TempDir(), "mounted", "new")

	require.NoError(t, MergeFileMountsIntoInitrd(rootfs, "boot/initrd.cpio", []specs.Mount{
		{Type: "bind", Source: source, Destination: "/mounted"},
	}))

	require.Equal(t, "new", lastContent(readArchive(t, filepath.Join(inside, "initrd.cpio")), "./mounted"))
	require.Equal(t, original, readFile(t, filepath.Join(outside, "initrd.cpio")), "the initrd outside the rootfs changed")
	requireOnlyFiles(t, outside, "initrd.cpio")
	requireOnlyFiles(t, inside, "initrd.cpio")
}

// Only root can change the owner of a file.
func TestMergeFileMountsIntoInitrdKeepsOwnerAsRoot(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("needs root, see make unittest_root")
	}

	dir := t.TempDir()
	initrdPath := filepath.Join(dir, "initrd.cpio")
	writeArchive(t, initrdPath, []archiveEntry{
		{name: "./original", mode: cpio.TypeReg | 0o644, content: "old"},
	})
	require.NoError(t, os.Chown(initrdPath, 1000, 1001))
	source := writeSource(t, dir, "mounted", "new")

	require.NoError(t, MergeFileMountsIntoInitrd(dir, "initrd.cpio", []specs.Mount{
		{Type: "bind", Source: source, Destination: "/mounted"},
	}))

	var st unix.Stat_t
	require.NoError(t, unix.Stat(initrdPath, &st))
	require.Equal(t, uint32(1000), st.Uid)
	require.Equal(t, uint32(1001), st.Gid)
}

// initrdUpdates returns, by name, every function that updates the initrd.
// Each mount list binds the regular file source, so that
// MergeFileMountsIntoInitrd opens the initrd.
func initrdUpdates(t *testing.T, source string) map[string]func(rootfs, initrdPath string) error {
	t.Helper()

	mounts := []specs.Mount{{Type: "bind", Source: source, Destination: "/mounted"}}
	return map[string]func(rootfs, initrdPath string) error{
		"copy": func(rootfs, initrdPath string) error {
			return CopyFileMountsToInitrd(rootfs, initrdPath, mounts)
		},
		"merge": func(rootfs, initrdPath string) error {
			return MergeFileMountsIntoInitrd(rootfs, initrdPath, mounts)
		},
		"add": func(rootfs, initrdPath string) error {
			return AddFileToInitrd(rootfs, initrdPath, "data", "/added")
		},
	}
}

// The image controls the initrd. A FIFO there must fail at once instead of
// blocking, and a directory must fail too.
func TestInitrdUpdatesRefuseNonRegularInitrd(t *testing.T) {
	source := writeSource(t, t.TempDir(), "mounted", "new")
	for name, update := range initrdUpdates(t, source) {
		t.Run(name, func(t *testing.T) {
			rootfs := t.TempDir()
			require.NoError(t, unix.Mkfifo(filepath.Join(rootfs, "fifo"), 0o600))
			require.NoError(t, os.Mkdir(filepath.Join(rootfs, "dir"), 0o755))

			require.ErrorIs(t, update(rootfs, "fifo"), confinedfd.ErrNotRegular)
			require.ErrorIs(t, update(rootfs, "dir"), confinedfd.ErrNotRegular)
		})
	}
}

// The annotation names an existing initrd, so a missing one is an error, and
// no file is created in its place.
func TestInitrdUpdatesDoNotCreateMissingInitrd(t *testing.T) {
	source := writeSource(t, t.TempDir(), "mounted", "new")
	for name, update := range initrdUpdates(t, source) {
		t.Run(name, func(t *testing.T) {
			rootfs := t.TempDir()

			require.ErrorIs(t, update(rootfs, "initrd.cpio"), os.ErrNotExist)
			_, err := os.Lstat(filepath.Join(rootfs, "initrd.cpio"))
			require.ErrorIs(t, err, os.ErrNotExist)
		})
	}
}

// A symlink at the initrd path resolves inside the rootfs.
func TestInitrdUpdatesStayInsideRootfs(t *testing.T) {
	source := writeSource(t, t.TempDir(), "mounted", "new")
	for name, update := range initrdUpdates(t, source) {
		t.Run(name, func(t *testing.T) {
			tmp := t.TempDir()
			rootfs := filepath.Join(tmp, "rootfs")
			require.NoError(t, os.Mkdir(rootfs, 0o755))
			outside := filepath.Join(tmp, "outside.cpio")
			writeArchive(t, outside, []archiveEntry{{name: "./original", mode: cpio.TypeReg | 0o644, content: "old"}})
			original := readFile(t, outside)

			require.NoError(t, os.Symlink("../outside.cpio", filepath.Join(rootfs, "relative")))
			require.NoError(t, os.Symlink(outside, filepath.Join(rootfs, "absolute")))

			require.ErrorIs(t, update(rootfs, "relative"), os.ErrNotExist)
			require.ErrorIs(t, update(rootfs, "absolute"), os.ErrNotExist)
			require.Equal(t, original, readFile(t, outside), "the initrd outside the rootfs changed")
		})
	}
}

type archiveEntry struct {
	name    string
	inode   int64
	links   int
	mode    cpio.FileMode
	content string
}

func writeArchive(t *testing.T, archivePath string, entries []archiveEntry) {
	t.Helper()
	f, err := os.Create(archivePath)
	require.NoError(t, err)
	w := cpio.NewWriter(f)
	for _, entry := range entries {
		hdr := &cpio.Header{
			Name: entry.name, Inode: entry.inode, Links: entry.links,
			Mode: entry.mode, Size: int64(len(entry.content)),
		}
		require.NoError(t, w.WriteHeader(hdr))
		_, err := w.Write([]byte(entry.content))
		require.NoError(t, err)
	}
	require.NoError(t, w.Close())
	require.NoError(t, f.Close())
}

func readArchive(t *testing.T, archivePath string) []archiveEntry {
	t.Helper()
	f, err := os.Open(archivePath)
	require.NoError(t, err)
	defer f.Close()

	var entries []archiveEntry
	r := cpio.NewReader(f)
	for {
		hdr, err := r.Next()
		if err == io.EOF {
			return entries
		}
		require.NoError(t, err)
		content, err := io.ReadAll(r)
		require.NoError(t, err)
		entries = append(entries, archiveEntry{
			name: hdr.Name, inode: hdr.Inode, links: hdr.Links,
			mode: hdr.Mode, content: string(content),
		})
	}
}

func writeSource(t *testing.T, dir, name, content string) string {
	t.Helper()
	filename := filepath.Join(dir, name)
	require.NoError(t, os.WriteFile(filename, []byte(content), 0o600))
	return filename
}

func readFile(t *testing.T, name string) []byte {
	t.Helper()
	content, err := os.ReadFile(name)
	require.NoError(t, err)
	return content
}

// requireOnlyFiles checks that dir holds the named files and nothing else, such
// as a temporary file that a merge left behind.
func requireOnlyFiles(t *testing.T, dir string, names ...string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	var found []string
	for _, entry := range entries {
		found = append(found, entry.Name())
	}
	require.ElementsMatch(t, names, found)
}

func countName(entries []archiveEntry, name string) int {
	count := 0
	for _, entry := range entries {
		if entry.name == name {
			count++
		}
	}
	return count
}

func lastContent(entries []archiveEntry, name string) string {
	var content string
	for _, entry := range entries {
		if entry.name == name {
			content = entry.content
		}
	}
	return content
}

func lastContentAtLookupPath(entries []archiveEntry, lookupPath string) string {
	var content string
	for _, entry := range entries {
		if archiveLookupPath(entry.name) == lookupPath {
			content = entry.content
		}
	}
	return content
}
