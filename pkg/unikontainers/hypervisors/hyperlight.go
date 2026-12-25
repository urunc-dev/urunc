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

package hypervisors

import (
	"errors"
	"strconv"
	"strings"

	"github.com/urunc-dev/urunc/pkg/unikontainers/types"
	"golang.org/x/sys/unix"
)

const (
	HyperlightVmm    VmmType = "hyperlight-unikraft"
	HyperlightBinary string  = "hluk"
)

var ErrHyperlightNoInitrd = errors.New("hyperlight-unikraft requires an initrd")

type Hyperlight struct {
	binaryPath string
	binary     string
}

// Stop kills the hyperlight process
func (h *Hyperlight) Stop(pid int) error {
	return killProcess(pid)
}

// UsesKVM returns a bool value depending on if the monitor uses KVM
func (h *Hyperlight) UsesKVM() bool {
	return true
}

// SupportsSharedfs returns a bool value depending on the monitor support for shared-fs
func (h *Hyperlight) SupportsSharedfs(_ string) bool {
	return false
}

// SupportsControlSocket reports that Hyperlight exposes no control socket.
func (h *Hyperlight) SupportsControlSocket() bool {
	return false
}

// UsesTUNTAP reports that hluk needs no tap: it serves the guest's sockets
// itself, each guest socket call becoming a call on a real socket hluk opens,
// so the guest shares the pod's network namespace, its address, routes and
// NetworkPolicy, with no tap in between.
func (h *Hyperlight) UsesTUNTAP() bool {
	return false
}

// netArgs opens the network of the container's namespace to the guest.
// hluk's default is no network at all, and --port alone only lets the guest
// serve: it can then connect nowhere, not even to a DNS server. A container
// expects the whole network of its namespace, outbound and inbound, so the
// guest gets both, with no hluk policy on top: the namespace and whatever
// NetworkPolicy applies to it stay the boundary, as they are for any other
// container. A container started with no network has no interface in its
// namespace, and the guest is then left to hluk's default, as a second
// boundary. A deployment can ask for another one, inside the namespace, by
// listing the ports the guest may serve on. The guest also gets the
// container's resolver configuration: the rootfs, or a snapshot of a guest
// booted elsewhere, carries its own, which knows nothing of the cluster's DNS.
func netArgs(args types.ExecArgs) []string {
	if args.Net.IP == "" {
		return nil
	}
	cmdArgs := append([]string{"--net"}, portArgs(args.Ports)...)
	if args.ResolvConf {
		cmdArgs = append(cmdArgs, "--resolv-conf="+types.ResolvConfPath)
	}
	return cmdArgs
}

// portArgs limits the ports the guest may serve on, as the ports annotation
// asks: any port without it, and otherwise each port or LOW-HIGH range
// listed, which urunc has already validated, as a --port of its own.
func portArgs(ports string) []string {
	if ports == "" {
		return []string{"--port=all"}
	}
	var cmdArgs []string
	for _, port := range strings.Split(ports, ",") {
		cmdArgs = append(cmdArgs, "--port="+port)
	}
	return cmdArgs
}

func (h *Hyperlight) RequestGuestShutdown(_ string) error {
	return ErrGuestShutdownNotSupported
}

// Path returns the path to the hluk binary.
func (h *Hyperlight) Path() string {
	return h.binaryPath
}

// Ok checks if the hluk binary is available.
// Binary availability is already verified by getVMMPath via exec.LookPath.
func (h *Hyperlight) Ok() error {
	return nil
}

func (h *Hyperlight) Signal(pid int, signal unix.Signal) error {
	return signalProcess(pid, signal)
}

// BuildExecCmd constructs the hluk command line: the kernel of the image,
// the initrd (the rootfs CPIO) sized by its scratch memory, plus whatever the
// unikernel asks for through MonitorCli, such as the guest command. hluk
// embeds a Unikraft kernel of its own, so the unikernel binary is passed as
// --kernel, which boots it in place of the embedded one, and an image
// without one is left to the embedded kernel. An image that ships a saved
// snapshot is resumed instead of booted.
func (h *Hyperlight) BuildExecCmd(args types.ExecArgs, ukernel types.Unikernel) ([]string, error) {
	extraMonArgs := ukernel.MonitorCli()
	// A snapshot is a saved guest, kernel and rootfs included, so hluk takes
	// no kernel, initrd or scratch memory with it, only what to run in it.
	if args.SnapshotPath != "" {
		cmdArgs := []string{h.binaryPath, "snapshot", "run", args.SnapshotPath}
		cmdArgs = append(cmdArgs, netArgs(args)...)
		cmdArgs = append(cmdArgs, extraMonArgs.OtherArgs...)
		return cmdArgs, nil
	}
	// Without an initrd hluk has nothing to boot but a kernel, so fail
	// here rather than let the guest start with no filesystem.
	if args.InitrdPath == "" {
		return nil, ErrHyperlightNoInitrd
	}

	cmdArgs := []string{h.binaryPath, "run"}
	if args.UnikernelPath != "" {
		cmdArgs = append(cmdArgs, "--kernel", args.UnikernelPath)
	}
	cmdArgs = append(cmdArgs, "--initrd", args.InitrdPath)
	// hluk sizes the guest by its scratch memory in MiB. Without a size (the
	// container has no memory limit), or with one too small to express in
	// MiB, hluk picks the size the runtime of the rootfs is tested with.
	if memMiB := bytesToMiB(args.MemSizeB); memMiB > 0 {
		cmdArgs = append(cmdArgs, "--scratch-mb", strconv.FormatUint(memMiB, 10))
	}
	cmdArgs = append(cmdArgs, netArgs(args)...)
	cmdArgs = append(cmdArgs, extraMonArgs.OtherArgs...)

	return cmdArgs, nil
}

// PreExec performs pre-execution setup. Hyperlight has no special pre-exec requirements.
func (h *Hyperlight) PreExec(_ types.ExecArgs) error {
	return nil
}
