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
	"encoding/json"
	"fmt"
	"io"
	"runtime"
	"strconv"

	"github.com/urunc-dev/urunc/pkg/unikontainers/types"
	"golang.org/x/sys/unix"
)

const (
	QemuVmm    VmmType = "qemu"
	QemuBinary string  = "qemu-system-"
	// QemuDataDir is where Qemu looks for its data files (e.g. BIOS).
	QemuDataDir string = "/usr/share/qemu"
)

type Qemu struct {
	binaryPath string
	binary     string
	vhost      bool
}

func (q *Qemu) Signal(pid int, signal unix.Signal) error {
	return signalProcess(pid, signal)
}

func (q *Qemu) Stop(pid int) error {
	return killProcess(pid)
}

func (q *Qemu) Ok() error {
	return nil
}

// UsesKVM returns a bool value depending on if the monitor uses KVM
func (q *Qemu) UsesKVM() bool {
	return true
}

// UsesTUNTAP reports that the guest gets its network through a tap device.
func (q *Qemu) UsesTUNTAP() bool {
	return true
}

// SupportsSharedfs returns a bool value depending on the monitor support for shared-fs
func (q *Qemu) SupportsSharedfs(_ string) bool {
	return true
}

// SupportsControlSocket reports that QEMU exposes a control socket (QMP).
func (q *Qemu) SupportsControlSocket() bool {
	return true
}

func (q *Qemu) Path() string {
	return q.binaryPath
}

func (q *Qemu) BuildExecCmd(args types.ExecArgs, ukernel types.Unikernel) ([]string, error) {
	qemuMem := BytesToStringMB(args.MemSizeB)
	exArgs := []string{
		q.binaryPath,
		"-m", qemuMem + "M",
		"-L", QemuDataDir, // Set the path for qemu bios/data
		"-cpu", "host", // Choose CPU
		"-enable-kvm",      // Enable KVM to use CPU virt extensions
		"-display", "none", // Disable graphic output
		"-vga", "none",
		"-serial", "stdio",
		"-monitor", "null",
	}
	// Expose the QMP socket only when socket_path is set. server=on,wait=off lets
	// QEMU boot without waiting for a client.
	if args.SocketPath != "" {
		exArgs = append(exArgs, "-qmp", "unix:"+args.SocketPath+",server=on,wait=off")
	}

	if args.VCPUs > 0 {
		exArgs = append(exArgs, "-smp", strconv.FormatUint(uint64(args.VCPUs), 10))
	}

	if args.Seccomp {
		// Enable Seccomp in QEMU. The sandbox options below:
		//   obsolete=deny          - Deny Obsolete system calls
		//   elevateprivileges=deny - Deny set*uid|gid system calls
		//   spawn=deny             - Deny *fork and execve
		//   resourcecontrol=deny   - Deny process affinity and scheduler priority
		exArgs = append(exArgs,
			"--sandbox", "on,obsolete=deny,elevateprivileges=deny,spawn=deny,resourcecontrol=deny",
		)
	}

	// TODO: explore alternative implementations
	if runtime.GOARCH == "arm64" {
		exArgs = append(exArgs, "-M", "virt")
	}

	exArgs = append(exArgs, "-kernel", args.UnikernelPath)
	if args.Net.TapDev != "" {
		netcli := ukernel.MonitorNetCli(args.Net.TapDev, args.Net.MAC)
		if len(netcli) == 0 {
			netdevArg := fmt.Sprintf("tap,id=net0,script=no,downscript=no,ifname=%s", args.Net.TapDev)
			if q.vhost {
				netdevArg += ",vhost=on"
			}
			exArgs = append(exArgs, "-netdev", netdevArg)

			devType := "virtio-net-pci"
			if runtime.GOARCH == "arm64" {
				devType = "virtio-net-device"
			}
			netCliDev := fmt.Sprintf("%s,netdev=net0,host_mtu=%d,mac=%s", devType, args.Net.MTU, args.Net.MAC)
			exArgs = append(exArgs, "-device", netCliDev)
		} else {
			exArgs = append(exArgs, netcli...)
		}
	} else {
		exArgs = append(exArgs, "-nic", "none")
	}

	blockArgs := ukernel.MonitorBlockCli()
	for _, blockArg := range blockArgs {
		if blockArg.ID != "" && blockArg.Path != "" {
			devArg := fmt.Sprintf("virtio-blk-pci,serial=%s,drive=%s,scsi=off", blockArg.ID, blockArg.ID)
			drvArg := fmt.Sprintf("format=raw,if=none,id=%s,file=%s", blockArg.ID, blockArg.Path)
			exArgs = append(exArgs, "-device", devArg, "-drive", drvArg)
		} else if len(blockArg.ExactArgs) > 0 {
			exArgs = append(exArgs, blockArg.ExactArgs...)
		}
	}

	if args.InitrdPath != "" {
		exArgs = append(exArgs, "-initrd", args.InitrdPath)
	}

	switch args.Sharedfs.Type {
	case "9pfs":
		// The 9p transport depends on the guest, so let the guest supply
		// the cli options; nil means no support for 9pfs
		sharedFSOption := ukernel.MonitorSharedfsCli(args.Sharedfs.Type, args.Sharedfs.Path)
		exArgs = append(exArgs, sharedFSOption...)
	case "virtiofs":
		objArg := fmt.Sprintf("memory-backend-file,id=mem,size=%sM,mem-path=/tmp,share=on", qemuMem)
		exArgs = append(exArgs,
			"-object", objArg,
			"-numa", "node,memdev=mem",
			"-chardev", "socket,id=char0,path=/tmp/vhostqemu",
			"-device", "vhost-user-fs-pci,queue-size=1024,chardev=char0,tag=fs0",
		)
	default:
		// Nothing to add
	}

	extraMonArgs := ukernel.MonitorCli()
	if extraMonArgs.ExtraInitrd != "" {
		exArgs = append(exArgs, "-initrd", extraMonArgs.ExtraInitrd)
	}
	exArgs = append(exArgs, extraMonArgs.OtherArgs...)

	if args.VAccelType == "vsock" {
		vsockArg := fmt.Sprintf("vhost-vsock-pci,id=vhost-vsock-pci0,guest-cid=%d", args.VSockDevID)
		exArgs = append(exArgs, "-device", vsockArg)
	}

	exArgs = append(exArgs, "-append", args.Command)
	return exArgs, nil
}

// PreExec performs pre-execution setup. QEMU has no special pre-exec requirements.
func (q *Qemu) PreExec(_ types.ExecArgs) error {
	return nil
}

// RequestGuestShutdown asks the guest to power down over QEMU's QMP socket.
// socketPath is already resolved and host-reachable, so it is dialed directly.
func (q *Qemu) RequestGuestShutdown(socketPath string) error {
	conn, err := dialControlSocket(socketPath)
	if err != nil {
		return err
	}
	defer conn.Close()

	dec := json.NewDecoder(io.LimitReader(conn, monitorResponseLimit))
	enc := json.NewEncoder(conn)

	// QEMU sends the QMP greeting unprompted right after connect.
	var greeting map[string]json.RawMessage
	err = dec.Decode(&greeting)
	if err != nil {
		return fmt.Errorf("failed to read the QMP greeting: %w", err)
	}

	// Capabilities negotiation is mandatory before any other command.
	err = qmpCommand(enc, dec, "qmp_capabilities")
	if err != nil {
		return err
	}

	return qmpCommand(enc, dec, "system_powerdown")
}

// qmpCommand sends an argument-less QMP command and reads until the command's
// own "return", skipping async events.
func qmpCommand(enc *json.Encoder, dec *json.Decoder, command string) error {
	err := enc.Encode(map[string]string{"execute": command})
	if err != nil {
		return fmt.Errorf("failed to send QMP command %q: %w", command, err)
	}

	for {
		var msg map[string]json.RawMessage
		err = dec.Decode(&msg)
		if err != nil {
			return fmt.Errorf("failed to read QMP response for %q: %w", command, err)
		}
		if errObj, ok := msg["error"]; ok {
			return fmt.Errorf("QEMU refused QMP command %q: %s", command, string(errObj))
		}
		if _, ok := msg["return"]; ok {
			return nil
		}
	}
}
