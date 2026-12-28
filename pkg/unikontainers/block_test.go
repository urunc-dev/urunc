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
	"strings"
	"testing"

	"github.com/moby/sys/mountinfo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urunc-dev/urunc/pkg/unikontainers/types"
)

func TestGetBlockDevice(t *testing.T) {
	// Create a mock partition
	tmpMnt := types.BlockDevParams{
		Source:     "proc",
		MountPoint: "/proc",
		FsType:     "proc",
		ID:         "",
	}

	rootFs, err := getMountInfo("/proc")
	assert.NoError(t, err, "Expected no error in getting block device")
	assert.Equal(t, tmpMnt.Source, rootFs.Source, "Incorrect image")
	assert.Equal(t, tmpMnt.MountPoint, rootFs.MountPoint, "Incorrect mountpoint")
	assert.Equal(t, tmpMnt.FsType, rootFs.FsType, "Expected filesystem type to be proc")
	assert.Equal(t, tmpMnt.ID, rootFs.ID, "Expected ID to be empty")
}

// TestFindMountInfoEscapedPath reproduces a bind mount whose source path
// contains a space, a tab or a backslash. The kernel octal-escapes these
// characters in mountinfo (e.g. a space becomes \040), so this makes sure
// that findMountInfo still matches the real, unescaped path against the
// parsed mountinfo entry.
func TestFindMountInfoEscapedPath(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		escapedRaw string
	}{
		{name: "space", path: "/mnt/my volume", escapedRaw: `/mnt/my\040volume`},
		{name: "tab", path: "/mnt/my\tvolume", escapedRaw: `/mnt/my\011volume`},
		{name: "backslash", path: `/mnt/my\volume`, escapedRaw: `/mnt/my\134volume`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			line := "36 35 8:1 / " + tt.escapedRaw + " rw,relatime shared:1 - ext4 /dev/sdb1 rw"
			mounts, err := mountinfo.GetMountsFromReader(strings.NewReader(line), nil)
			assert.NoError(t, err, "expected the synthetic mountinfo line to parse")

			blockDev, err := findMountInfo(mounts, tt.path)
			assert.NoError(t, err, "expected the escaped mount point to match the real path")
			assert.Equal(t, "/dev/sdb1", blockDev.Source)
			assert.Equal(t, "ext4", blockDev.FsType)
			assert.Equal(t, tt.path, blockDev.MountPoint)
		})
	}
}

// TestExtractBootFiles checks that only the boot files leave the container
// rootfs. An image that is configured through annotations has no urunc.json,
// so a missing urunc.json must not be an error, and an existing one stays in
// the rootfs.
func TestExtractBootFiles(t *testing.T) {
	const (
		kernel = "/unikernel/kernel"
		initrd = "/unikernel/initrd"
	)

	tests := []struct {
		name      string
		initrd    string
		uruncJSON bool
	}{
		{name: "without urunc.json"},
		{name: "without urunc.json, with initrd", initrd: initrd},
		{name: "with urunc.json", uruncJSON: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rootfs := t.TempDir()
			target := t.TempDir()

			bootFiles := []string{kernel}
			if tt.initrd != "" {
				bootFiles = append(bootFiles, tt.initrd)
			}
			require.NoError(t, os.Mkdir(filepath.Join(rootfs, "unikernel"), 0o755))
			for _, f := range bootFiles {
				require.NoError(t, os.WriteFile(filepath.Join(rootfs, f), []byte(f), 0o600))
			}
			if tt.uruncJSON {
				require.NoError(t, os.WriteFile(filepath.Join(rootfs, uruncJSONFilename), []byte("{}"), 0o600))
			}

			require.NoError(t, extractBootFiles(rootfs, target, kernel, tt.initrd))

			for _, f := range bootFiles {
				data, err := os.ReadFile(filepath.Join(target, f))
				require.NoError(t, err, "%s must be in the target", f)
				assert.Equal(t, f, string(data))
				assert.NoFileExists(t, filepath.Join(rootfs, f))
			}
			assert.NoFileExists(t, filepath.Join(target, uruncJSONFilename))
			if tt.uruncJSON {
				assert.FileExists(t, filepath.Join(rootfs, uruncJSONFilename))
			}
		})
	}
}
