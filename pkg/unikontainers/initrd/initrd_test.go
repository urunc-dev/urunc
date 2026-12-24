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
	originalInfo, err := os.Stat(initrdPath)
	require.NoError(t, err)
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
	require.True(t, os.SameFile(originalInfo, info), "initrd was replaced")
	require.Equal(t, os.FileMode(0o640), info.Mode().Perm())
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

			require.NoError(t, addMissingParents(w, lookupName, make(map[string]struct{}), newInodeAllocator()))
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

// Linux drops a file whose parent directory does not exist. So the missing
// parents, and only them, must get a record. A record for an existing directory
// would reset its mode, and a record for a symlink would replace the symlink.
func TestCopyFileMountsToInitrdAddsOnlyMissingParents(t *testing.T) {
	etc := archiveEntry{name: "./etc", inode: 1, links: 2, mode: cpio.TypeDir | 0o700}
	kernelDir := archiveEntry{name: "kernel", inode: 1, links: 2, mode: cpio.TypeDir | 0o755}
	run := archiveEntry{name: "run", inode: 2, links: 2, mode: cpio.TypeDir | 0o755}
	varDir := archiveEntry{name: "var", inode: 3, links: 2, mode: cpio.TypeDir | 0o755}
	varRun := archiveEntry{name: "var/run", inode: 4, links: 1, mode: cpio.TypeSymlink | 0o777, content: "/run"}
	zeros := make([]byte, 512)

	tests := []struct {
		name         string
		initrd       [][]byte
		destinations []string
		expected     []string
	}{
		{
			name:         "missing parents are added once",
			initrd:       [][]byte{newArchive(t, etc)},
			destinations: []string{"/etc/app/conf/a", "/etc/app/b"},
			expected:     []string{"./etc/app", "./etc/app/conf", "/etc/app/conf/a", "/etc/app/b"},
		},
		{
			name:         "existing parent",
			initrd:       [][]byte{newArchive(t, etc)},
			destinations: []string{"/etc/hosts"},
			expected:     []string{"/etc/hosts"},
		},
		{
			name:         "file under the root directory",
			initrd:       [][]byte{newArchive(t)},
			destinations: []string{"/mounted"},
			expected:     []string{"/mounted"},
		},
		{
			name:         "parent in the second archive",
			initrd:       [][]byte{newArchive(t, kernelDir), zeros, newArchive(t, etc), zeros},
			destinations: []string{"/etc/hosts", "/opt/file"},
			expected:     []string{"/etc/hosts", "./opt", "/opt/file"},
		},
		{
			name:         "symlink parent",
			initrd:       [][]byte{newArchive(t, run, varDir, varRun)},
			destinations: []string{"/var/run/file"},
			expected:     []string{"/var/run/file"},
		},
		{
			// /run/app might exist, and its record would reset its mode.
			name:         "parent behind a symlink",
			initrd:       [][]byte{newArchive(t, run, varDir, varRun)},
			destinations: []string{"/var/run/app/file", "/var/lib/file"},
			expected:     []string{"/var/run/app/file", "./var/lib", "/var/lib/file"},
		},
		{
			// The names of a compressed archive are unknown.
			name:         "compressed archive after an uncompressed one",
			initrd:       [][]byte{newArchive(t, kernelDir), {0x1f, 0x8b, 0x08, 0x00}},
			destinations: []string{"/etc/hosts"},
			expected:     []string{"/etc/hosts"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			initrdPath := filepath.Join(dir, "initrd.cpio")
			original := bytes.Join(tt.initrd, nil)
			require.NoError(t, os.WriteFile(initrdPath, original, 0o600))
			source := writeSource(t, dir, "mounted", "new")
			// A mount of a directory is skipped, along with its parents.
			mounts := []specs.Mount{{Type: "bind", Source: dir, Destination: "/skipped/directory"}}
			for _, destination := range tt.destinations {
				mounts = append(mounts, specs.Mount{Type: "bind", Source: source, Destination: destination})
			}

			require.NoError(t, CopyFileMountsToInitrd(dir, "initrd.cpio", mounts))

			updated := readFile(t, initrdPath)
			require.Equal(t, original, updated[:len(original)], "existing records changed")
			appended := writeSource(t, dir, "appended.cpio", string(updated[len(original):]))
			var names []string
			for _, entry := range readArchive(t, appended) {
				names = append(names, entry.name)
				if entry.name[0] == '.' {
					require.Equal(t, cpio.FileMode(cpio.TypeDir|0o755), entry.mode, entry.name)
				} else {
					require.Equal(t, "new", entry.content, entry.name)
				}
			}
			require.Equal(t, tt.expected, names)
		})
	}
}

// readCounter counts the reads of an initrd and keeps the highest offset.
type readCounter struct {
	*bytes.Reader
	reads  int
	offset int64
}

func (r *readCounter) ReadAt(p []byte, offset int64) (int, error) {
	r.reads++
	r.offset = max(r.offset, offset)
	return r.Reader.ReadAt(p, offset)
}

func TestFindNames(t *testing.T) {
	const limit = 100
	content := string(bytes.Repeat([]byte("a"), 1<<20))
	archive := newArchive(t,
		archiveEntry{name: "big", mode: cpio.TypeReg | 0o644, content: content},
		archiveEntry{name: "./etc", mode: cpio.TypeDir | 0o755},
		archiveEntry{name: "/link", mode: cpio.TypeSymlink | 0o777, content: "etc"},
		archiveEntry{name: "last", mode: cpio.TypeDir | 0o755},
	)
	paddedName := newArchive(t, archiveEntry{name: "etc\x00\x00\x00\x00", mode: cpio.TypeDir | 0o755})
	negativeSize := newArchive(t, archiveEntry{name: "etc", mode: cpio.TypeDir | 0o755})
	copy(negativeSize[54:62], "-0000070")

	tests := []struct {
		name     string
		initrd   []byte
		wanted   []string
		maxReads int
		found    map[string]bool
		complete bool
		reads    int
	}{
		{"stops at the last wanted name", archive, []string{"etc"}, limit, map[string]bool{"etc": false}, true, 2},
		{"reports symlinks", archive, []string{"etc", "link"}, limit, map[string]bool{"etc": false, "link": true}, true, 3},
		// Four records, the trailer and the end of the file.
		{"missing name", archive, []string{"etc", "opt"}, limit, map[string]bool{"etc": false}, true, 6},
		{"limit before the end", archive, []string{"last"}, 3, map[string]bool{}, false, 3},
		{"limit at the wanted name", archive, []string{"last"}, 4, map[string]bool{"last": false}, true, 4},
		{"limit in zeros", make([]byte, 1<<20), []string{"etc"}, 3, map[string]bool{}, false, 3},
		{"empty initrd", nil, []string{"etc"}, limit, map[string]bool{}, true, 1},
		{"name with more than one NUL", paddedName, []string{"etc"}, limit, map[string]bool{"etc": false}, true, 1},
		{"not an archive", []byte("\x7fELF"), []string{"etc"}, limit, map[string]bool{}, false, 1},
		{"truncated header", archive[:newcHeaderSize-1], []string{"big"}, limit, map[string]bool{}, false, 1},
		{"truncated name", archive[:newcHeaderSize+1], []string{"big"}, limit, map[string]bool{}, false, 1},
		{"negative size", negativeSize, []string{"opt"}, limit, map[string]bool{}, false, 1},
		{"archive at an unaligned offset", append([]byte{0}, archive...), []string{"etc"}, limit, map[string]bool{}, false, 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wanted := make(map[string]struct{})
			for _, name := range tt.wanted {
				wanted[name] = struct{}{}
			}
			initrd := &readCounter{Reader: bytes.NewReader(tt.initrd)}

			found, complete, err := findNames(initrd, wanted, tt.maxReads)

			require.NoError(t, err)
			require.Equal(t, tt.found, found)
			require.Equal(t, tt.complete, complete)
			require.Equal(t, tt.reads, initrd.reads)
			require.LessOrEqual(t, initrd.offset, int64(len(tt.initrd)))
		})
	}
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
	require.NoError(t, os.WriteFile(archivePath, newArchive(t, entries...), 0o600))
}

func newArchive(t *testing.T, entries ...archiveEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := cpio.NewWriter(&buf)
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
	return buf.Bytes()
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
