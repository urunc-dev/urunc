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

	securejoin "github.com/cyphar/filepath-securejoin"
	"github.com/opencontainers/runtime-spec/specs-go"
	"github.com/urunc-dev/urunc/pkg/unikontainers/initrd"
	"github.com/urunc-dev/urunc/pkg/unikontainers/types"
	"github.com/urunc-dev/urunc/pkg/unikontainers/unikernels"
)

// TODO: Find and set the correct size for the tmpfs in the host
const tmpfsSizeForInitrdRootfs = "65536k"

type initrdRootfs struct {
	mounts      []specs.Mount
	mountedPath string
	initrdPath  string
	guestType   string
}

func (i initrdRootfs) preSetup() error {
	return nil
}

func (i initrdRootfs) postSetup() error {
	initrdHostFullPath, err := securejoin.SecureJoin(i.mountedPath, i.initrdPath)
	if err != nil {
		return fmt.Errorf("failed to resolve guest's initrd path: %w", err)
	}

	// i.mounts holds only bind mounts, as the initrd package expects.
	if i.guestType == unikernels.UnikraftUnikernel {
		err = initrd.MergeFileMountsIntoInitrd(initrdHostFullPath, i.mounts)
	} else {
		err = initrd.CopyFileMountsToInitrd(initrdHostFullPath, i.mounts)
	}
	if err != nil {
		return fmt.Errorf("failed to update guest's initrd: %w", err)
	}

	return nil
}

func (i initrdRootfs) getMounts() ([]specs.Mount, []StagedMount, error) {
	return []specs.Mount{
		bindMount(i.mountedPath, containerRootfsMountPath, true, false, "nodev", "nosuid", "noexec"),
		tmpfsMount("/tmp", tmpfsSizeForInitrdRootfs),
	}, nil, nil
}

func (i initrdRootfs) getBlockDevs() ([]types.BlockDevParams, error) {
	return nil, nil
}

// TODO: Return an array instead of a single struct
func (i initrdRootfs) getSharedDirs() (types.SharedfsParams, error) {
	return types.SharedfsParams{}, nil
}

func (i initrdRootfs) preStartCmd() []string {
	return nil
}
