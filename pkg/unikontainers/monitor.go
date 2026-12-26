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
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"

	"golang.org/x/sys/unix"

	m "github.com/urunc-dev/urunc/internal/metrics"
	"github.com/urunc-dev/urunc/pkg/unikontainers/hypervisors"
	"github.com/urunc-dev/urunc/pkg/unikontainers/types"
	"github.com/urunc-dev/urunc/pkg/unikontainers/unikernels"
)

// ExecMonitor is the entry point of the urunc process libcontainer starts
// inside the monitor's container. It reads the monitor spec, finalizes the
// environment for the monitor execution and execs it.
func ExecMonitor(metrics m.Writer) error {
	// The ReadyPipeFD is passed as ExtraFle with libcontainer, but in order to do
	// so, it gets CLOEXEC cleared. Therefore, restore it before spawning any child
	// (e.g. virtiofsd from PreStartCmd): so the child does not inherit it.
	syscall.CloseOnExec(ReadyPipeFD)
	// this function is supposed to be called after the libcontainer has created the
	// monitor container and is therefore in "/".
	const pivotedRoot = "/"

	ms, err := LoadMonitorSpec(pivotedRoot)
	if err != nil {
		sigErr := signalReady(false)
		if sigErr != nil {
			uniklog.WithError(sigErr).Error("failed to signal the failed start")
		}
		return fmt.Errorf("failed to read the monitor spec: %w", err)
	}
	metrics.Capture(m.TS14)

	err = runMonitor(metrics, ms)
	if err != nil {
		uniklog.WithError(err).Error("setting up execution environment for monitor")
		sigErr := signalReady(false)
		if sigErr != nil {
			uniklog.WithError(sigErr).Error("failed to signal the failed start")
		}

		return errors.Join(err, sigErr)
	}

	return nil
}

// runMonitor sets up the monitor's network and guest command, drops to the
// container user and execve's the monitor. Every failure returns to caller
// On success it does not return.
func runMonitor(metrics m.Writer, ms monitorSpec) error {
	// The monitor's environment is not carried in the spec: libcontainer already
	// gave this process the environment it configured for the monitor.
	ms.ExecArgs.Environment = os.Environ()

	unikernel, err := unikernels.New(ms.UnikernelType)
	if err != nil {
		return err
	}

	// TODO simplify this
	monitorsConfig := map[string]types.MonitorConfig{ms.MonitorType: ms.MonitorCfg}
	vmm, err := hypervisors.NewVMM(hypervisors.VmmType(ms.MonitorType), monitorsConfig)
	if err != nil {
		return err
	}

	netArgs, err := SetupNet(vmm.UsesTUNTAP(), ms.NetworkType, ms.User.UID, ms.User.GID)
	if err != nil {
		return fmt.Errorf("failed to setup network: %w", err)
	}
	metrics.Capture(m.TS16)
	// SetupNet does not resolve DNS; carry the server resolved at spec build.
	netArgs.DNSServer = ms.DNSServer
	ms.ExecArgs.Net = netArgs
	ms.GuestParams.Net = netArgs

	// Confine the boot file paths under containerRootfsMountPath. In the
	// libcontainer setup the pivot to the new rootfs has already taken
	// place and SecureJoin resolves the image's symlinks against the
	// container's image rootfs
	ms.ExecArgs.UnikernelPath, err = confineToContainerRootfs(ms.ExecArgs.UnikernelPath)
	if err != nil {
		return err
	}
	ms.ExecArgs.InitrdPath, err = confineToContainerRootfs(ms.ExecArgs.InitrdPath)
	if err != nil {
		return err
	}
	ms.ExecArgs.SnapshotPath, err = confineToContainerRootfs(ms.ExecArgs.SnapshotPath)
	if err != nil {
		return err
	}
	ms.GuestParams.Block, err = confineBlockSources(ms.GuestParams.Block)
	if err != nil {
		return err
	}

	ms.ExecArgs.Command, err = buildUnikernelCommand(unikernel, ms.GuestParams)
	if err != nil {
		return err
	}

	err = dropBoundingCaps(ms.DropBounding)
	if err != nil {
		return err
	}

	// Drop to the container user, which also clears the capabilities the tap
	// device needed. From here on the monitor runs unprivileged.
	err = setupUser(ms.User)
	if err != nil {
		return err
	}

	// A root user keeps its capabilities across setupUser.
	err = dropPermittedCaps(ms.DropPermitted)
	if err != nil {
		return err
	}
	metrics.Capture(m.TS17)

	// Create the socket directory after setupUser, so the monitor's user owns
	// it and a non-root monitor can bind there. The monitor creates the socket.
	if vmm.SupportsControlSocket() && ms.ExecArgs.SocketPath != "" {
		sockDir := filepath.Dir(ms.ExecArgs.SocketPath)
		if err = os.MkdirAll(sockDir, 0o700); err != nil {
			return fmt.Errorf("failed to create control socket directory %q: %w", sockDir, err)
		}
	}

	err = spawnProcess(ms.PreStartCmd)
	if err != nil {
		return err
	}

	execCmd, err := vmm.BuildExecCmd(ms.ExecArgs, unikernel)
	if err != nil {
		return err
	}

	// Report a successful setup to "urunc start" over the ready pipe, only after
	// the command has been built. signalReady closes the pipe, so it is not left
	// open in the monitor after the execve.
	err = signalReady(true)
	if err != nil {
		return err
	}

	return execMonitor(metrics, vmm, ms.ExecArgs, execCmd)
}

// dropBoundingCaps drops caps from the bounding set of the calling thread and
// locks the goroutine to it. The bounding set is per thread, and execve uses
// the one of the thread that calls it. CAP_SETPCAP stays effective after it
// leaves the bounding set, so the order of caps does not matter.
func dropBoundingCaps(caps []string) error {
	if len(caps) == 0 {
		return nil
	}
	runtime.LockOSThread()
	for _, capab := range caps {
		num, ok := monSetupCaps[capab]
		if !ok {
			return fmt.Errorf("unknown capability %q to drop from the bounding set", capab)
		}
		err := unix.Prctl(unix.PR_CAPBSET_DROP, uintptr(num), 0, 0, 0)
		if err != nil {
			return fmt.Errorf("could not drop %s from the bounding set: %w", capab, err)
		}
	}

	return nil
}

// dropPermittedCaps drops caps from the permitted and effective sets of the
// calling thread and locks the goroutine to it. With no_new_privs, execve
// keeps the permitted capabilities that are also in the bounding set, so a
// capability the container declares only in the latter must leave the former.
func dropPermittedCaps(caps []string) error {
	if len(caps) == 0 {
		return nil
	}
	runtime.LockOSThread()
	hdr := unix.CapUserHeader{Version: unix.LINUX_CAPABILITY_VERSION_3}
	// Version 3 splits every set in two 32-bit words.
	var data [2]unix.CapUserData
	err := unix.Capget(&hdr, &data[0])
	if err != nil {
		return fmt.Errorf("could not get the capabilities: %w", err)
	}
	for _, capab := range caps {
		num, ok := monSetupCaps[capab]
		if !ok {
			return fmt.Errorf("unknown capability %q to drop from the permitted set", capab)
		}
		word, mask := num/32, uint32(1)<<(num%32)
		data[word].Permitted &^= mask
		data[word].Effective &^= mask
	}
	err = unix.Capset(&hdr, &data[0])
	if err != nil {
		return fmt.Errorf("could not drop %v from the permitted set: %w", caps, err)
	}

	return nil
}
