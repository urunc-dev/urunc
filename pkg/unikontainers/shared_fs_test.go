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
	"strconv"
	"testing"

	"github.com/opencontainers/runtime-spec/specs-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/urunc-dev/urunc/pkg/unikontainers/types"
)

// The virtiofsd binary is mounted first, so that the rest of the mounts, e.g.
// the container's rootfs, hide it if they overlap.
func TestSharedfsRootfsVirtiofsdMountFirst(t *testing.T) {
	t.Parallel()

	s := sharedfsRootfs{
		mountedPath: t.TempDir(),
		sfsType:     "virtiofs",
		vfsdConfig:  types.ExtraBinConfig{Path: "/usr/libexec/virtiofsd"},
	}
	mounts, _, err := s.getMounts()
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(mounts), 2)
	assert.Equal(t, "/usr/libexec/virtiofsd", mounts[0].Destination)
	assert.Equal(t, containerRootfsMountPath, mounts[1].Destination)
}

// specBindMount returns a bind mount of a spec, with the rbind and rw
// options.
func specBindMount(source string, dest string) specs.Mount {
	return specs.Mount{
		Type:        "bind",
		Source:      source,
		Destination: dest,
		Options:     []string{"rbind", "rw"},
	}
}

// rebaseBindMounts resolves each destination in the image. The destination
// then moves under the container's rootfs mount. A destination over the whole
// rootfs fails. Nesting is checked after the symlinks of the image resolve.
func TestRebaseBindMounts(t *testing.T) {
	t.Parallel()

	image := t.TempDir()
	err := os.MkdirAll(filepath.Join(image, "usr", "lib"), 0o755)
	require.NoError(t, err)
	links := map[string]string{
		"lib":      "/usr/lib",
		"datalink": "/data",
		"rootlink": "/",
		"uplink":   "../..",
	}
	for name, target := range links {
		err = os.Symlink(target, filepath.Join(image, name))
		require.NoError(t, err)
	}

	tests := []struct {
		name  string
		dests []string
		// want holds the destinations under the container's rootfs mount.
		want       []string
		wantNested bool
		wantFail   bool
	}{
		{name: "plain path", dests: []string{"/data"}, want: []string{"/data"}},
		{name: "symlink of the image", dests: []string{"/lib/modules"}, want: []string{"/usr/lib/modules"}},
		{name: "dot-dot above the root", dests: []string{"/../../data"}, want: []string{"/data"}},
		{name: "path under a symlink to the root", dests: []string{"/rootlink/data"}, want: []string{"/data"}},
		{name: "root", dests: []string{"/"}, wantFail: true},
		{name: "dot-dot back to the root", dests: []string{"/data/.."}, wantFail: true},
		{name: "symlink to the root", dests: []string{"/rootlink"}, wantFail: true},
		{name: "symlink above the root", dests: []string{"/uplink"}, wantFail: true},
		{name: "root after another bind mount", dests: []string{"/data", "/"}, wantFail: true},
		{name: "siblings", dests: []string{"/data", "/logs"}, want: []string{"/data", "/logs"}},
		{
			name:  "name with another bind mount as prefix",
			dests: []string{"/data", "/database"},
			want:  []string{"/data", "/database"},
		},
		{
			// The parent hides the child, as in runc. Both paths cross
			// only the image.
			name:  "parent after its child",
			dests: []string{"/data/sub", "/data"},
			want:  []string{"/data/sub", "/data"},
		},
		{
			name:       "child after its parent",
			dests:      []string{"/data", "/data/sub"},
			want:       []string{"/data", "/data/sub"},
			wantNested: true,
		},
		{
			// The second bind mount hides the first one, as in runc.
			name:       "same destination twice",
			dests:      []string{"/data", "/data"},
			want:       []string{"/data", "/data"},
			wantNested: true,
		},
		{
			name:       "nesting after other bind mounts",
			dests:      []string{"/logs", "/data", "/cache", "/data/a/b"},
			want:       []string{"/logs", "/data", "/cache", "/data/a/b"},
			wantNested: true,
		},
		{
			// The paths of the spec look unrelated.
			name:       "nesting through a symlink of the image",
			dests:      []string{"/data", "/datalink/sub"},
			want:       []string{"/data", "/data/sub"},
			wantNested: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var mounts []specs.Mount
			for i, d := range tc.dests {
				mounts = append(mounts, specBindMount("/vol/"+strconv.Itoa(i), d))
			}
			got, nested, err := rebaseBindMounts(image, mounts)
			if tc.wantFail {
				assert.ErrorContains(t, err, "can not cover the container's rootfs")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.wantNested, nested)
			require.Len(t, got, len(tc.want))
			for i, m := range got {
				assert.Equal(t, containerRootfsMountPath+tc.want[i], m.Destination)
				assert.Equal(t, mounts[i].Source, m.Source)
				assert.Equal(t, mounts[i].Options, m.Options)
			}
		})
	}
}

// With nesting, getMounts stages every bind mount on an unbindable tmpfs and
// returns the destinations in order. A staged mount loses its propagation
// options, which getMounts returns with the destination. Without nesting, the
// bind mounts stay at their destinations.
func TestSharedfsRootfsStagesNestedBindMounts(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		dests []string
		// wantDests holds the destinations of the mounts after /tmp.
		wantDests  []string
		wantStaged []string
	}{
		{
			name: "no bind mounts",
		},
		{
			name:      "bind mounts without nesting",
			dests:     []string{"/data", "/logs"},
			wantDests: []string{"/cntrRootfs/data", "/cntrRootfs/logs"},
		},
		{
			// Every bind mount is staged. The order holds after the
			// placement.
			name:       "nested bind mounts",
			dests:      []string{"/logs", "/data", "/data/sub"},
			wantDests:  []string{"/.urunc_staged", "/.urunc_staged/0", "/.urunc_staged/1", "/.urunc_staged/2"},
			wantStaged: []string{"/logs", "/data", "/data/sub"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var binds []specs.Mount
			var wantStaged []StagedMount
			for i, d := range tc.dests {
				m := specBindMount("/vol/"+strconv.Itoa(i), d)
				m.Options = []string{"rbind", "rslave", "rw", "unbindable"}
				binds = append(binds, m)
			}
			for _, d := range tc.wantStaged {
				wantStaged = append(wantStaged, StagedMount{Destination: d, Propagation: []string{"rslave", "unbindable"}})
			}
			s := sharedfsRootfs{mountedPath: t.TempDir(), sfsType: "9pfs", mounts: binds}
			mounts, staged, err := s.getMounts()
			require.NoError(t, err)
			assert.Equal(t, wantStaged, staged)

			var dests []string
			for _, m := range mounts {
				dests = append(dests, m.Destination)
			}
			require.Equal(t, append([]string{containerRootfsMountPath, "/tmp"}, tc.wantDests...), dests)
			if tc.wantStaged == nil {
				// Without staging, the bind mounts keep their options.
				for i, b := range binds {
					assert.Equal(t, b.Options, mounts[2+i].Options)
				}
				return
			}

			// move_mount fails to take a mount out of a shared parent,
			// and a recursive bind must not copy the staging tmpfs.
			assert.Equal(t, "tmpfs", mounts[2].Type)
			assert.Contains(t, mounts[2].Options, "unbindable")
			// A staged mount differs from the spec in its destination
			// and in its propagation options. The options of the spec
			// stay as they are.
			for i, b := range binds {
				assert.Equal(t, b.Source, mounts[3+i].Source)
				assert.Equal(t, []string{"rbind", "rw"}, mounts[3+i].Options)
				assert.Equal(t, []string{"rbind", "rslave", "rw", "unbindable"}, b.Options)
			}
		})
	}
}
