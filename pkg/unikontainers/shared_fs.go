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
	"fmt"
	"path/filepath"
	"strings"

	securejoin "github.com/cyphar/filepath-securejoin"
	"github.com/opencontainers/runtime-spec/specs-go"
	"github.com/urunc-dev/urunc/pkg/unikontainers/hypervisors"
	"github.com/urunc-dev/urunc/pkg/unikontainers/types"
)

// TODO: Find and set the correct size for the tmpfs in the host
const tmpfsSizeFor9pfsRootfs = "65536k"

type sharedfsRootfs struct {
	mounts      []specs.Mount
	vfsdConfig  types.ExtraBinConfig
	sharedPath  string
	mountedPath string
	sfsType     string
	memory      uint64
}

func (s sharedfsRootfs) preSetup() error {
	return nil
}

func (s sharedfsRootfs) postSetup() error {
	return nil
}

func (s sharedfsRootfs) getMounts() ([]specs.Mount, []StagedMount, error) {
	// Get the virtiofsd binary from host in monRootfs first, so that the rest
	// of the mounts hide it if they overlap. Then mount the container's rootfs
	// inside the monitor rootfs and the container's volumes on top of it.
	var mounts []specs.Mount
	if s.sfsType == "virtiofs" {
		mounts = append(mounts, bindMount(s.vfsdConfig.Path, s.vfsdConfig.Path, true, true))
	}
	mounts = append(mounts, bindMount(s.mountedPath, containerRootfsMountPath, true, false, "nodev", "nosuid", "noexec"))

	tmpfsSize := chooseTmpfsSize(s.sfsType, s.memory)
	mounts = append(mounts, tmpfsMount("/tmp", tmpfsSize))

	bindMounts, nested, err := rebaseBindMounts(s.mountedPath, s.mounts)
	if err != nil {
		return nil, nil, err
	}
	// With nesting, the bind mounts are staged first. placeStagedMounts
	// moves the staged mounts to their destinations.
	var staged []StagedMount
	if nested {
		bindMounts, staged = stageBindMounts(bindMounts)
	}
	mounts = append(mounts, bindMounts...)

	return mounts, staged, nil
}

func (s sharedfsRootfs) getBlockDevs() ([]types.BlockDevParams, error) {
	return nil, nil
}

func (s sharedfsRootfs) getSharedDirs() (types.SharedfsParams, error) {
	return types.SharedfsParams{
		Path: containerRootfsMountPath,
		Type: s.sfsType,
	}, nil
}

func (s sharedfsRootfs) preStartCmd() []string {
	if s.sfsType == "9pfs" {
		return nil
	}
	// The virtiofsd argv, with the binary itself as the first element so it can be
	// both stored in the monitor spec and spawned later by spawnProcess.
	argv := []string{
		s.vfsdConfig.Path,
		"--socket-path=" + types.VirtiofsSocketPath,
		"--shared-dir",
		s.sharedPath,
	}

	if s.vfsdConfig.Options != "" {
		argv = append(argv, strings.Fields(s.vfsdConfig.Options)...)
	}

	return argv
}

func chooseTmpfsSize(sfsType string, mem uint64) string {
	if sfsType == "9pfs" {
		return tmpfsSizeFor9pfsRootfs
	}

	// For virtiofs, Qemu and virtiofsd are using a host file
	// to share the VM's RAM and hence the size of this file
	// should be the same as guest's memory. This file will
	// be placed under /tmp and we need to mount /tmp with enough
	// memory for this.
	// However, since /tmp might be used from the monitors for other
	// things too, we add one more MB extra.
	tmpMountMem := mem + (1024 * 1024)
	tmpMountMemStr := hypervisors.BytesToStringMB(tmpMountMem) + "m"

	return tmpMountMemStr
}

// rebaseBindMounts adjusts the Destination path of the bind mounts passed to the
// guest to the mountpoint of the container's rootfs inside the monitor rootfs.
// Each destination is first resolved inside the container's rootfs, so the
// symlinks of the image stay inside the rootfs.
//
// Arguments:
//   - containerRootfs: the path of the container's rootfs on the host.
//   - mounts: the bind mounts, as onlyBindMounts selects them.
//
// Returns:
//   - the bind mounts with their new destinations, in order.
//   - whether a bind mount lies on or under an earlier one.
//   - an error when a destination can not be resolved or covers the whole
//     container rootfs.
func rebaseBindMounts(containerRootfs string, mounts []specs.Mount) ([]specs.Mount, bool, error) {
	var result []specs.Mount
	nested := false
	for _, m := range mounts {
		// Resolve the destination against the real container rootfs,
		// and then re-root the resolved path under the container
		// rootfs mount inside the monitor rootfs, where the mount is
		// actually applied.
		resolved, err := securejoin.SecureJoin(containerRootfs, m.Destination)
		if err != nil {
			return nil, false, err
		}
		rel, err := filepath.Rel(containerRootfs, resolved)
		if err != nil {
			return nil, false, err
		}
		if rel == "." {
			return nil, false, fmt.Errorf("the mount of %s can not cover the container's rootfs", m.Source)
		}
		dest := filepath.Join(containerRootfsMountPath, rel)
		for i := 0; i < len(result) && !nested; i++ {
			nested = hasPathPrefix(dest, result[i].Destination)
		}
		result = append(result, specs.Mount{
			Type:        "bind",
			Source:      m.Source,
			Destination: dest,
			Options:     m.Options,
		})
	}

	return result, nested, nil
}
