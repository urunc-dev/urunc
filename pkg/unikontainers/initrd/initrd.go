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
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/cavaliergopher/cpio"
	securejoin "github.com/cyphar/filepath-securejoin"
	pathrs "github.com/cyphar/filepath-securejoin/pathrs-lite"
	"github.com/opencontainers/runtime-spec/specs-go"
	"github.com/urunc-dev/urunc/pkg/unikontainers/internal/confinedfd"
	"golang.org/x/sys/unix"
)

const maxNewcInode int64 = 1<<32 - 1

const (
	newcHeaderSize = 110
	trailerName    = "TRAILER!!!"
)

// inodeAllocator prevents newly merged entries from colliding with existing
// c_ino values. Unikraft treats repeated inodes with multiple links as hard
// links, even when the records have different file types.
type inodeAllocator struct {
	used map[int64]struct{}
	next int64
}

func newInodeAllocator() *inodeAllocator {
	return &inodeAllocator{
		used: make(map[int64]struct{}),
		next: 1,
	}
}

func (a *inodeAllocator) reserve(inode int64) {
	a.used[inode] = struct{}{}
}

func (a *inodeAllocator) allocate() (int64, error) {
	for a.next <= maxNewcInode {
		inode := a.next
		a.next++
		if _, exists := a.used[inode]; exists {
			continue
		}
		a.used[inode] = struct{}{}
		return inode, nil
	}

	return 0, errors.New("newc inode space exhausted")
}

// addInitrdRecord writes one file to the initrd as a cpio record.
//
// Arguments:
//   - w: the cpio writer of the initrd.
//   - content: the content of the file. addInitrdRecord streams fileInfo.Size
//     bytes from content.
//   - fileInfo: the mode, owner, modification time and size of the record.
//   - name: the path of the file inside the archive.
//   - inode: the inode number of the record.
//
// Returns:
//   - an error when the header or the content can not be written, or when
//     content has fewer than fileInfo.Size bytes.
func addInitrdRecord(w *cpio.Writer, content io.Reader, fileInfo *unix.Stat_t, name string, inode int64) error {
	hdr := &cpio.Header{
		Name:    name,
		Inode:   inode,
		Mode:    cpio.FileMode(fileInfo.Mode),
		Uid:     int(fileInfo.Uid),
		Guid:    int(fileInfo.Gid),
		ModTime: time.Unix(fileInfo.Mtim.Sec, fileInfo.Mtim.Nsec),
		Size:    fileInfo.Size,
	}
	err := w.WriteHeader(hdr)
	if err != nil {
		return fmt.Errorf("could not write header in initrd: %w", err)
	}
	_, err = io.CopyN(w, content, fileInfo.Size)
	if err != nil {
		return fmt.Errorf("could not write contents in initrd: %w", err)
	}

	return nil
}

func CopyFileToInitrd(w *cpio.Writer, srcFile string, destFile string) error {
	return copyFileToInitrdWithInode(w, srcFile, destFile, 0)
}

func copyFileToInitrdWithInode(w *cpio.Writer, srcFile string, destFile string, inode int64) error {
	// Only a regular file has content, so every other file is skipped.
	// OpenHostWithStat checks the opened inode. The record header and the
	// content both come from that inode.
	src, fileInfo, err := confinedfd.OpenHostWithStat(srcFile)
	if errors.Is(err, confinedfd.ErrNotRegular) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("could not open file %s: %w", srcFile, err)
	}
	defer src.Close()

	err = addInitrdRecord(w, src, &fileInfo, destFile, inode)
	if err != nil {
		return fmt.Errorf("could not add record for %s: %w", srcFile, err)
	}

	return nil
}

// openInitrd opens the initrd inside the container rootfs.
//
// Arguments:
//   - rootfs: the container rootfs that holds the initrd.
//   - initrdPath: the initrd inside rootfs.
//   - flags: the open(2) flags of the returned file.
//
// Returns:
//   - the open initrd.
//   - an error when rootfs or the initrd can not be opened, or when the
//     initrd is not a regular file. A missing rootfs and a missing initrd
//     both fail the update, so the error does not tell them apart.
func openInitrd(rootfs string, initrdPath string, flags int) (*os.File, error) {
	root, err := confinedfd.OpenRoot(rootfs)
	if err != nil {
		return nil, err
	}
	defer root.Close()

	return confinedfd.OpenAt(root, initrdPath, flags)
}

// openInitrdDir opens the directory that holds the initrd inside the container
// rootfs.
//
// Arguments:
//   - rootfs: the container rootfs that holds the initrd.
//   - initrdPath: the initrd inside rootfs. A symlink resolves inside rootfs,
//     and the directory is the one of the file behind the symlink.
//
// Returns:
//   - an O_PATH fd of the directory.
//   - the name of the initrd in the directory, which is not a symlink.
//   - an error when rootfs or the directory can not be opened.
func openInitrdDir(rootfs string, initrdPath string) (*os.File, string, error) {
	resolved, err := securejoin.SecureJoin(rootfs, initrdPath)
	if err != nil {
		return nil, "", err
	}
	rel, err := filepath.Rel(rootfs, resolved)
	if err != nil {
		return nil, "", err
	}
	resolved = filepath.Join("/", rel)

	root, err := confinedfd.OpenRoot(rootfs)
	if err != nil {
		return nil, "", err
	}
	defer root.Close()

	dir, err := pathrs.OpenatInRoot(root, filepath.Dir(resolved))
	if err != nil {
		return nil, "", err
	}

	return dir, filepath.Base(resolved), nil
}

// CopyFileMountsToInitrd appends the files of the given mounts to the initrd
// as a new archive member.
//
// Arguments:
//   - rootfs: the container rootfs that holds the initrd.
//   - initrdPath: the initrd inside rootfs. The initrd must be an existing
//     regular file.
//   - mounts: the mounts whose regular files are appended. The caller should
//     pass only bind mounts.
//
// Returns:
//   - an error when the initrd can not be opened or is not a regular file, or
//     when a file can not be appended.
func CopyFileMountsToInitrd(rootfs string, initrdPath string, mounts []specs.Mount) error {
	f, err := openInitrd(rootfs, initrdPath, os.O_WRONLY|os.O_APPEND)
	if err != nil {
		return fmt.Errorf("could not open %s: %w", initrdPath, err)
	}
	defer f.Close()

	w := cpio.NewWriter(f)
	for _, m := range mounts {
		err = CopyFileToInitrd(w, m.Source, m.Destination)
		if err != nil {
			return fmt.Errorf("could not add file %s to initrd: %w", m.Source, err)
		}
	}
	err = w.Close()
	if err != nil {
		return fmt.Errorf("could not close initrd: %w", err)
	}

	return nil
}

// MergeFileMountsIntoInitrd adds regular-file bind mounts before the trailer
// of an uncompressed newc archive. The merged archive is written to a temporary
// file next to the initrd, which replaces the initrd only on success. A failed
// merge therefore leaves the initrd untouched.
//
// Arguments:
//   - rootfs: the container rootfs that holds the initrd.
//   - initrdPath: the initrd inside rootfs. The initrd must be an existing
//     regular file. Without a regular file in mounts, the initrd is not
//     opened.
//   - mounts: the mounts whose regular files are added. The caller should
//     pass only bind mounts.
//
// Returns:
//   - an error when a mount source can not be read, when the initrd can not
//     be opened or is not a regular file, when the initrd is not a valid newc
//     archive, when a mount destination conflicts with an entry of the initrd,
//     or when the update fails.
func MergeFileMountsIntoInitrd(rootfs string, initrdPath string, mounts []specs.Mount) (retErr error) {
	fileMounts, err := regularFileBindMounts(mounts)
	if err != nil {
		return err
	}
	if len(fileMounts) == 0 {
		return nil
	}

	// The read, the temporary file and the rename use one open directory, so no
	// path is resolved again between them. OpenAt and Create take dir as their
	// root. openInitrdDir leaves no symlink in name, so name is the initrd
	// itself.
	dir, name, err := openInitrdDir(rootfs, initrdPath)
	if err != nil {
		return fmt.Errorf("could not open the directory of %s: %w", initrdPath, err)
	}
	defer dir.Close()
	initrdFile, err := confinedfd.OpenAt(dir, name, os.O_RDONLY)
	if err != nil {
		return fmt.Errorf("could not open %s: %w", initrdPath, err)
	}
	defer initrdFile.Close()

	trailerOffset, entries, inodes, err := inspectInitrd(initrdFile)
	if err != nil {
		return fmt.Errorf("could not parse %s: %w", initrdPath, err)
	}

	tmpName := ".initrd.tmp-" + rand.Text()
	tmpFile, err := confinedfd.Create(dir, tmpName, os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("could not create temporary file for %s: %w", initrdPath, err)
	}
	defer func() {
		if retErr != nil {
			tmpFile.Close()
			_ = unix.Unlinkat(int(dir.Fd()), tmpName, 0)
		}
	}()

	if err := copyOwnerAndMode(initrdFile, tmpFile); err != nil {
		return fmt.Errorf("could not copy owner and mode of %s: %w", initrdPath, err)
	}
	if err := writeMergedInitrd(tmpFile, initrdFile, trailerOffset, fileMounts, entries, inodes); err != nil {
		return err
	}
	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("could not close temporary file for %s: %w", initrdPath, err)
	}
	if err := unix.Renameat(int(dir.Fd()), tmpName, int(dir.Fd()), name); err != nil {
		return fmt.Errorf("could not replace %s: %w", initrdPath, err)
	}

	return nil
}

// copyOwnerAndMode sets the owner and the permission bits of dst to the ones of
// src.
func copyOwnerAndMode(src, dst *os.File) error {
	var st unix.Stat_t
	if err := unix.Fstat(int(src.Fd()), &st); err != nil {
		return err
	}
	if err := dst.Chown(int(st.Uid), int(st.Gid)); err != nil {
		return err
	}
	return dst.Chmod(os.FileMode(st.Mode).Perm())
}

// writeMergedInitrd copies the records of an initrd up to its trailer, then adds
// the file mounts and a new trailer.
//
// Arguments:
//   - dst: the empty file that gets the merged initrd.
//   - src: the initrd.
//   - trailerOffset, entries, inodes: what inspectInitrd returned for src.
//     Every record that writeMergedInitrd adds goes into entries and inodes.
//   - fileMounts: the mounts to add. Every source is a regular file.
//
// Returns:
//   - an error when a destination conflicts with an entry of the initrd, or
//     when a read or a write fails.
func writeMergedInitrd(dst, src *os.File, trailerOffset int64, fileMounts []specs.Mount, entries map[string]cpio.FileMode, inodes *inodeAllocator) error {
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("could not seek in initrd: %w", err)
	}
	if _, err := io.CopyN(dst, src, trailerOffset); err != nil {
		return fmt.Errorf("could not copy initrd: %w", err)
	}

	w := cpio.NewWriter(dst)
	for _, mount := range fileMounts {
		archiveName, err := archivePath(mount.Destination)
		if err != nil {
			return err
		}
		lookupName := archiveLookupPath(archiveName)
		if err := checkDestinationConflict(lookupName, entries); err != nil {
			return fmt.Errorf("could not add mount destination %s to initrd: %w", mount.Destination, err)
		}
		if err := addMissingParents(w, lookupName, entries, inodes); err != nil {
			return err
		}
		inode, err := inodes.allocate()
		if err != nil {
			return fmt.Errorf("could not allocate inode for file %s: %w", archiveName, err)
		}
		if err := copyFileToInitrdWithInode(w, mount.Source, archiveName, inode); err != nil {
			return fmt.Errorf("could not add file %s to initrd: %w", mount.Source, err)
		}
		entries[lookupName] = cpio.TypeReg
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("could not close initrd writer: %w", err)
	}

	return nil
}

// checkDestinationConflict rejects a destination the guest could not unpack: a
// file replacing a directory, or a file below an entry that can not hold it. The
// archive itself would stay valid, so the guest would only fail later at boot.
//
// Arguments:
//   - lookupName: the destination, as archiveLookupPath returns it.
//   - entries: the type of every entry in the archive, by lookup path.
//
// Returns:
//   - an error when the destination is a directory, or when one of its parents
//     is neither a directory nor a symlink. A symlink may point at a directory.
func checkDestinationConflict(lookupName string, entries map[string]cpio.FileMode) error {
	if mode, exists := entries[lookupName]; exists && mode&cpio.ModeType == cpio.TypeDir {
		return fmt.Errorf("%s is a directory in the initrd", lookupName)
	}

	parentName := ""
	for _, component := range strings.Split(path.Dir(lookupName), "/") {
		if component == "" || component == "." {
			continue
		}
		parentName = path.Join(parentName, component)
		mode, exists := entries[parentName]
		if !exists {
			continue
		}
		if fileType := mode & cpio.ModeType; fileType != cpio.TypeDir && fileType != cpio.TypeSymlink {
			return fmt.Errorf("%s is not a directory in the initrd", parentName)
		}
	}

	return nil
}

func regularFileBindMounts(mounts []specs.Mount) ([]specs.Mount, error) {
	var fileMounts []specs.Mount
	for _, mount := range mounts {
		info, err := os.Stat(mount.Source)
		if err != nil {
			return nil, fmt.Errorf("could not stat file %s: %w", mount.Source, err)
		}
		if info.Mode().IsRegular() {
			fileMounts = append(fileMounts, mount)
		}
	}
	return fileMounts, nil
}

func inspectInitrd(f *os.File) (int64, map[string]cpio.FileMode, *inodeAllocator, error) {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return 0, nil, nil, err
	}

	r := cpio.NewReader(f)
	entries := make(map[string]cpio.FileMode)
	inodes := newInodeAllocator()
	var trailerOffset int64
	for {
		hdr, err := r.Next()
		if errors.Is(err, io.EOF) {
			if err := validateTrailerAt(f, trailerOffset); err != nil {
				return 0, nil, nil, err
			}
			return trailerOffset, entries, inodes, nil
		}
		if err != nil {
			return 0, nil, nil, fmt.Errorf("could not read newc record at offset %d: %w", trailerOffset, err)
		}
		entries[archiveLookupPath(hdr.Name)] = hdr.Mode
		inodes.reserve(hdr.Inode)
		if _, err := io.Copy(io.Discard, r); err != nil {
			return 0, nil, nil, err
		}
		offset, err := f.Seek(0, io.SeekCurrent)
		if err != nil {
			return 0, nil, nil, err
		}
		trailerOffset = (offset + 3) &^ 3
	}
}

func validateTrailerAt(f *os.File, offset int64) error {
	var header [newcHeaderSize]byte
	n, err := f.ReadAt(header[:], offset)
	if err != nil {
		if errors.Is(err, io.EOF) && n == 0 {
			return fmt.Errorf("missing newc trailer at offset %d: reached physical EOF", offset)
		}
		return fmt.Errorf("could not read newc trailer header at offset %d: %w", offset, err)
	}

	magic := string(header[:6])
	if magic != "070701" && magic != "070702" {
		return fmt.Errorf("invalid newc trailer at offset %d: unsupported magic %q", offset, magic)
	}

	size, err := strconv.ParseUint(string(header[54:62]), 16, 32)
	if err != nil {
		return fmt.Errorf("invalid newc trailer at offset %d: invalid file size: %w", offset, err)
	}
	if size != 0 {
		return fmt.Errorf("invalid newc trailer at offset %d: file size is %d, not zero", offset, size)
	}

	nameSize, err := strconv.ParseUint(string(header[94:102]), 16, 32)
	if err != nil {
		return fmt.Errorf("invalid newc trailer at offset %d: invalid name size: %w", offset, err)
	}
	expectedName := trailerName + "\x00"
	if nameSize != uint64(len(expectedName)) {
		return fmt.Errorf("invalid newc trailer at offset %d: name size is %d, not %d", offset, nameSize, len(expectedName))
	}

	name := make([]byte, len(expectedName))
	if _, err := f.ReadAt(name, offset+newcHeaderSize); err != nil {
		return fmt.Errorf("could not read newc trailer name at offset %d: %w", offset, err)
	}
	if string(name) != expectedName {
		return fmt.Errorf("invalid newc trailer at offset %d: name is not %q", offset, trailerName)
	}

	return nil
}

func archivePath(destination string) (string, error) {
	if !path.IsAbs(destination) {
		return "", fmt.Errorf("initrd mount destination %q is not absolute", destination)
	}
	// The supported Unikraft image flow uses the ./ namespace. Keeping all new
	// records there also makes parent lookup and later-record replacement consistent.
	return "./" + archiveLookupPath(destination), nil
}

func archiveLookupPath(name string) string {
	return strings.TrimPrefix(path.Clean(name), "/")
}

func addMissingParents(w *cpio.Writer, lookupName string, entries map[string]cpio.FileMode, inodes *inodeAllocator) error {
	parentName := ""
	for _, component := range strings.Split(path.Dir(lookupName), "/") {
		if component == "" || component == "." {
			continue
		}
		parentName = path.Join(parentName, component)
		if _, exists := entries[parentName]; exists {
			continue
		}

		archiveName := "./" + parentName
		inode, err := inodes.allocate()
		if err != nil {
			return fmt.Errorf("could not allocate inode for directory %s: %w", archiveName, err)
		}
		// Two is the conventional minimum link count for a directory. Unique
		// allocated inodes keep Unikraft from treating unrelated entries as hard links.
		hdr := &cpio.Header{Name: archiveName, Inode: inode, Mode: cpio.TypeDir | 0o755, Links: 2}
		if err := w.WriteHeader(hdr); err != nil {
			return fmt.Errorf("could not add directory %s to initrd: %w", archiveName, err)
		}
		entries[parentName] = hdr.Mode
	}
	return nil
}

// AddFileToInitrd appends one file to the initrd as a new archive member.
//
// Arguments:
//   - rootfs: the container rootfs that holds the initrd.
//   - initrdPath: the initrd inside rootfs. The initrd must be an existing
//     regular file.
//   - data: the content of the file.
//   - name: the path of the file inside the archive.
//
// Returns:
//   - an error when the initrd can not be opened or is not a regular file, or
//     when the file can not be appended.
func AddFileToInitrd(rootfs string, initrdPath string, data string, name string) error {
	f, err := openInitrd(rootfs, initrdPath, os.O_WRONLY|os.O_APPEND)
	if err != nil {
		return fmt.Errorf("could not open %s: %w", initrdPath, err)
	}
	defer f.Close()

	w := cpio.NewWriter(f)
	fileInfo := unix.Stat_t{
		Mode: unix.S_IFREG | 0400,
		Size: int64(len(data)),
		Mtim: unix.Timespec{Sec: time.Now().Unix()},
		Uid:  0,
		Gid:  0,
	}
	err = addInitrdRecord(w, strings.NewReader(data), &fileInfo, name, 0)
	if err != nil {
		return fmt.Errorf("could not add file %s to initrd: %w", name, err)
	}

	err = w.Close()
	if err != nil {
		return fmt.Errorf("could not close initrd: %w", err)
	}

	return nil
}
