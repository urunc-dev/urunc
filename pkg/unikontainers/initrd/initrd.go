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
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/cavaliergopher/cpio"
	"github.com/opencontainers/runtime-spec/specs-go"
	"github.com/sirupsen/logrus"
	"github.com/urunc-dev/urunc/pkg/unikontainers/internal/confinedfd"
	"golang.org/x/sys/unix"
)

const maxNewcInode int64 = 1<<32 - 1

const (
	newcHeaderSize = 110
	// newcMaxNameSize is PATH_MAX, the longest name that Linux unpacks.
	newcMaxNameSize = 4096
	trailerName     = "TRAILER!!!"
)

// maxInitrdReads bounds the reads of findNames, since the image controls the
// initrd. A header takes one read, so it is also the limit of the headers.
const maxInitrdReads = 1 << 18

var initrdLog = logrus.WithField("subsystem", "initrd")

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

// CopyFileMountsToInitrd appends the files of the given mounts to the initrd
// as a new archive member, along with their parent directories that are missing
// from the initrd. Linux does not create the parents of a file on its own, and
// skips the file without an error.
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
	fileMounts, err := regularFileBindMounts(mounts)
	if err != nil {
		return err
	}
	existingNames, err := findExistingParents(rootfs, initrdPath, fileMounts)
	if err != nil {
		return err
	}

	f, err := openInitrd(rootfs, initrdPath, os.O_WRONLY|os.O_APPEND)
	if err != nil {
		return fmt.Errorf("could not open %s: %w", initrdPath, err)
	}
	defer f.Close()

	w := cpio.NewWriter(f)
	inodes := newInodeAllocator()
	for _, m := range fileMounts {
		err = addMissingParents(w, archiveLookupPath(m.Destination), existingNames, inodes)
		if err != nil {
			return err
		}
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

// findExistingParents returns the parent directories of the given file mounts
// that need no record in the initrd. A record for a directory that exists
// resets its mode and its owner, and a record for a symlink replaces the
// symlink. Therefore, a parent that might exist counts as existing. The initrd
// is not opened if every file is directly under the root directory.
//
// Arguments:
//   - rootfs: the container rootfs that holds the initrd.
//   - initrdPath: the initrd inside rootfs.
//   - fileMounts: the mounts of regular files.
//
// Returns:
//   - the existing parents, by their archiveLookupPath.
//   - an error when the initrd can not be opened or read.
func findExistingParents(rootfs string, initrdPath string, fileMounts []specs.Mount) (map[string]struct{}, error) {
	parents := make(map[string]struct{})
	for _, m := range fileMounts {
		for dir := path.Dir(archiveLookupPath(m.Destination)); dir != "." && dir != "/"; dir = path.Dir(dir) {
			parents[dir] = struct{}{}
		}
	}
	if len(parents) == 0 {
		return parents, nil
	}

	f, err := openInitrd(rootfs, initrdPath, os.O_RDONLY)
	if err != nil {
		return nil, fmt.Errorf("could not open %s: %w", initrdPath, err)
	}
	defer f.Close()

	found, complete, err := findNames(f, parents, maxInitrdReads)
	if err != nil {
		return nil, fmt.Errorf("could not read %s: %w", initrdPath, err)
	}
	for dir := range parents {
		_, exists := found[dir]
		if exists {
			continue
		}
		if complete && !isBehindSymlink(dir, found) {
			delete(parents, dir)
			continue
		}
		initrdLog.Warnf("could not check if %s has the directory /%s, the file mounts under it are lost if it does not", initrdPath, dir)
	}

	return parents, nil
}

// isBehindSymlink reports whether a parent of dir is a symlink. In that case
// dir exists under another name, if it exists.
func isBehindSymlink(dir string, found map[string]bool) bool {
	for parent := path.Dir(dir); parent != "."; parent = path.Dir(parent) {
		if found[parent] {
			return true
		}
	}
	return false
}

// findNames searches the initrd for the wanted names. An initrd can consist of
// several archives with zeros between them, so the search goes on after a
// trailer. findNames reads only the headers, and stops as soon as it finds
// every name.
//
// Arguments:
//   - initrd: the initrd to search.
//   - wanted: the names to search for, by their archiveLookupPath.
//   - maxReads: the maximum number of reads.
//
// Returns:
//   - the names that were found. The value is true if the last record of the
//     name is a symlink.
//   - whether the names that were not found are missing from the initrd. It is
//     false when the search stopped early, because of maxReads or because of
//     content that is not an uncompressed newc archive.
//   - an error when the initrd can not be read.
func findNames(initrd io.ReaderAt, wanted map[string]struct{}, maxReads int) (map[string]bool, bool, error) {
	found := make(map[string]bool, len(wanted))
	buf := make([]byte, newcHeaderSize+newcMaxNameSize)
	var offset int64
	for range maxReads {
		if len(found) == len(wanted) {
			return found, true, nil
		}
		n, err := initrd.ReadAt(buf, offset)
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, false, err
		}
		if n == 0 {
			return found, true, nil
		}
		zeros := n - len(bytes.TrimLeft(buf[:n], "\x00"))
		if zeros > 0 {
			offset += int64(zeros)
			continue
		}
		// Linux accepts a header only at a multiple of 4.
		if offset%4 != 0 {
			return found, false, nil
		}
		name, isSymlink, size, ok := parseNewcRecord(buf[:n])
		if !ok {
			return found, false, nil
		}
		name = archiveLookupPath(name)
		_, isWanted := wanted[name]
		if isWanted {
			found[name] = isSymlink
		}
		offset += size
	}

	return found, len(found) == len(wanted), nil
}

// parseNewcRecord parses the header and the name at the start of a newc
// record. It does not use the cpio reader, which can only read the content of
// a file in order to skip it.
//
// Arguments:
//   - data: the start of the record. It must hold the header and the name.
//
// Returns:
//   - the name of the record.
//   - whether the record is a symlink.
//   - the size of the record, up to the next one.
//   - false when data is not a newc record.
func parseNewcRecord(data []byte) (string, bool, int64, bool) {
	if len(data) < newcHeaderSize {
		return "", false, 0, false
	}
	magic := string(data[:6])
	if magic != "070701" && magic != "070702" {
		return "", false, 0, false
	}
	mode, modeErr := strconv.ParseUint(string(data[14:22]), 16, 32)
	fileSize, fileErr := strconv.ParseUint(string(data[54:62]), 16, 32)
	nameSize, nameErr := strconv.ParseUint(string(data[94:102]), 16, 32)
	if modeErr != nil || fileErr != nil || nameErr != nil {
		return "", false, 0, false
	}
	nameEnd := newcHeaderSize + int64(nameSize)
	if nameSize == 0 || nameEnd > int64(len(data)) {
		return "", false, 0, false
	}

	// The name ends at the first NUL. Some tools align the content of the file
	// with more of them.
	name, _, _ := bytes.Cut(data[newcHeaderSize:nameEnd], []byte{0})
	size := (nameEnd + 3) &^ 3
	size = (size + int64(fileSize) + 3) &^ 3

	return string(name), mode&unix.S_IFMT == unix.S_IFLNK, size, true
}

// MergeFileMountsIntoInitrd adds regular-file bind mounts before the trailer
// of an uncompressed newc archive. The archive is fully parsed before the
// disposable initrd is updated in place.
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
//     archive, or when the update fails.
func MergeFileMountsIntoInitrd(rootfs string, initrdPath string, mounts []specs.Mount) (retErr error) {
	fileMounts, err := regularFileBindMounts(mounts)
	if err != nil {
		return err
	}
	if len(fileMounts) == 0 {
		return nil
	}

	initrdFile, err := openInitrd(rootfs, initrdPath, os.O_RDWR)
	if err != nil {
		return fmt.Errorf("could not open %s: %w", initrdPath, err)
	}
	defer func() {
		if err := initrdFile.Close(); err != nil {
			closeErr := fmt.Errorf("could not close %s: %w", initrdPath, err)
			if retErr == nil {
				retErr = closeErr
			} else {
				retErr = errors.Join(retErr, closeErr)
			}
		}
	}()

	trailerOffset, existingNames, inodes, err := inspectInitrd(initrdFile)
	if err != nil {
		return fmt.Errorf("could not parse %s: %w", initrdPath, err)
	}
	if err := initrdFile.Truncate(trailerOffset); err != nil {
		return fmt.Errorf("could not truncate %s: %w", initrdPath, err)
	}
	if _, err := initrdFile.Seek(trailerOffset, io.SeekStart); err != nil {
		return fmt.Errorf("could not seek in %s: %w", initrdPath, err)
	}

	w := cpio.NewWriter(initrdFile)
	for _, mount := range fileMounts {
		archiveName, err := archivePath(mount.Destination)
		if err != nil {
			return err
		}
		lookupName := archiveLookupPath(archiveName)
		if err := addMissingParents(w, lookupName, existingNames, inodes); err != nil {
			return err
		}
		inode, err := inodes.allocate()
		if err != nil {
			return fmt.Errorf("could not allocate inode for file %s: %w", archiveName, err)
		}
		if err := copyFileToInitrdWithInode(w, mount.Source, archiveName, inode); err != nil {
			return fmt.Errorf("could not add file %s to initrd: %w", mount.Source, err)
		}
		existingNames[lookupName] = struct{}{}
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("could not close initrd writer: %w", err)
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

func inspectInitrd(f *os.File) (int64, map[string]struct{}, *inodeAllocator, error) {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return 0, nil, nil, err
	}

	r := cpio.NewReader(f)
	names := make(map[string]struct{})
	inodes := newInodeAllocator()
	var trailerOffset int64
	for {
		hdr, err := r.Next()
		if errors.Is(err, io.EOF) {
			if err := validateTrailerAt(f, trailerOffset); err != nil {
				return 0, nil, nil, err
			}
			return trailerOffset, names, inodes, nil
		}
		if err != nil {
			return 0, nil, nil, fmt.Errorf("could not read newc record at offset %d: %w", trailerOffset, err)
		}
		names[archiveLookupPath(hdr.Name)] = struct{}{}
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

func addMissingParents(w *cpio.Writer, lookupName string, existingNames map[string]struct{}, inodes *inodeAllocator) error {
	parentName := ""
	for _, component := range strings.Split(path.Dir(lookupName), "/") {
		if component == "" || component == "." {
			continue
		}
		parentName = path.Join(parentName, component)
		if _, exists := existingNames[parentName]; exists {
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
		existingNames[parentName] = struct{}{}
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
