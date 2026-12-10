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

package unikernels

import (
	"fmt"
	"runtime"
	"strings"

	"github.com/urunc-dev/urunc/pkg/unikontainers/types"
)

const HermitUnikernel string = "hermit"

type Hermit struct {
	Command string
	Monitor string
	Net     HermitNet
}

type HermitNet struct {
	Address   string
	Mask      int
	Gateway   string
	DNSServer string
}

func (h *Hermit) CommandString() (string, error) {
	var args []string

	// Hermit takes the gateway as part of ip=<ip>/<prefix>:<gateway>.
	if h.Net.Address != "" {
		ip := fmt.Sprintf("%s/%d", h.Net.Address, h.Net.Mask)
		if h.Net.Gateway != "" {
			ip += ":" + h.Net.Gateway
			if h.Net.DNSServer != "" {
				// Leave hostname, device and autoconf empty before the DNS server.
				ip += "::::" + h.Net.DNSServer
			}
		}
		args = append(args, "ip="+ip)
	}

	// Add separator ONLY if we have net args AND a command
	appArgs := strings.TrimSpace(h.Command)
	if len(args) > 0 && appArgs != "" {
		args = append(args, "--")
	}

	if appArgs != "" {
		args = append(args, appArgs)
	}

	return strings.Join(args, " "), nil
}

func (h *Hermit) SupportsBlock() bool {
	return false
}

func (h *Hermit) SupportsFS(fsType string) bool {
	return fsType == "initrd"
}

func (h *Hermit) MonitorNetCli(ifName string, mac string) []string {
	switch h.Monitor {
	case "qemu":
		var deviceArgs string

		// QEMU on x86_64 typically uses virtio-net-pci.
		// On arm64 virtio-net-device is the safer default.
		if runtime.GOARCH == "arm64" {
			deviceArgs = "virtio-net-device,netdev=net0"
		} else {
			deviceArgs = "virtio-net-pci,netdev=net0,disable-legacy=on"
		}

		if mac != "" {
			deviceArgs += ",mac=" + mac
		}

		return []string{
			"-netdev", fmt.Sprintf("tap,id=net0,ifname=%s,script=no,downscript=no", ifName),
			"-device", deviceArgs,
		}
	default:
		return nil
	}
}

func (h *Hermit) MonitorBlockCli() []types.MonitorBlockArgs {
	return nil
}

// MonitorSharedfsCli is nil since we have not checked the support of
// shared-fs for hermit.
func (h *Hermit) MonitorSharedfsCli(_ string, _ string) []string {
	return nil
}

func (h *Hermit) MonitorCli() types.MonitorCliArgs {
	return types.MonitorCliArgs{
		OtherArgs: []string{"-no-reboot"},
	}
}

// MaxVCPUs returns the highest vCPU count that Hermit boots with and uses.
//
// Returns:
//   - 16 on arm64. Hermit passes the CPU index to PSCI CPU_ON instead of the
//     MPIDR. KVM gives the first 16 vCPUs an MPIDR equal to their index, so
//     the boot hangs with more vCPUs.
//   - 255 elsewhere. On x86_64, Hermit reads only the ACPI MADT entries with
//     an 8-bit APIC ID, and keeps the APIC IDs in 8 bits.
func (h *Hermit) MaxVCPUs() uint {
	if runtime.GOARCH == "arm64" {
		return 16
	}
	return 255
}

func (h *Hermit) Init(data types.UnikernelParams) error {

	if data.Net.Mask != "" {
		mask, err := subnetMaskToCIDR(data.Net.Mask)
		if err != nil {
			return err
		}
		h.Net.Address = data.Net.IP
		h.Net.Gateway = data.Net.Gateway
		h.Net.Mask = mask
		h.Net.DNSServer = data.Net.DNSServer
	}

	h.Command = strings.Join(data.CmdLine, " ")
	h.Monitor = data.Monitor

	return nil
}

func newHermit() *Hermit {
	return new(Hermit)
}
