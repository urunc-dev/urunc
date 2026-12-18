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

package network

import (
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/urunc-dev/urunc/internal/constants"
)

// StaticIPAddr is the address of the tap device. The tap device and the guest
// share a /30, so that the guest hides as few as possible of the addresses
// that the pod can reach.
var StaticIPAddr = constants.StaticNetworkTapIP + "/30"

const staticMask = "255.255.255.252"

// StaticNetwork gives the guest a private address behind NAT. The pod keeps
// its own address, so the containers of the pod that urunc hands over to runc
// keep their network while the guest runs.
type StaticNetwork struct {
}

// natRules returns the iptables rules of the nat table that connect the guest
// to eth, the interface of the pod, whose address is podIP:
//   - the connections of the guest leave with the address of the pod,
//   - a new connection to the pod goes to the guest, unless a container of the
//     pod listens on its port, as in a pod without a guest,
//   - TCP goes to the guest only from its SYN, so that a connection that the
//     pod opened before the rules were added stays in the pod.
//
// The rules are appended, so the rules that a service mesh added to the pod
// before the guest started come first.
func natRules(eth, podIP string) [][]string {
	in := []string{"PREROUTING", "-i", eth, "-d", podIP}
	toGuest := []string{"-j", "DNAT", "--to-destination", constants.StaticNetworkUnikernelIP}
	return [][]string{
		{"POSTROUTING", "-s", StaticIPAddr, "-o", eth, "-j", "MASQUERADE"},
		slices.Concat(in, []string{"-m", "socket", "--nowildcard", "-j", "RETURN"}),
		slices.Concat(in, []string{"-p", "tcp", "--syn"}, toGuest),
		slices.Concat(in, []string{"!", "-p", "tcp"}, toGuest),
	}
}

// addNATRules enables IP forwarding and adds the rules of natRules that are not
// there yet, so that a container that restarts in the same pod does not add
// them twice. On a failure it removes the rules that it added.
func addNATRules(iptables, eth, podIP string) error {
	file, err := os.OpenFile("/proc/sys/net/ipv4/ip_forward", os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("failed to open /proc/sys/net/ipv4/ip_forward: %w", err)
	}
	defer file.Close()
	if _, err = file.WriteString("1"); err != nil {
		return fmt.Errorf("failed to enable IP forwarding: %w", err)
	}

	var added [][]string
	for _, rule := range natRules(eth, podIP) {
		if iptablesNAT(iptables, "-C", rule) == nil {
			continue
		}
		if err = iptablesNAT(iptables, "-A", rule); err != nil {
			for _, r := range added {
				if delErr := iptablesNAT(iptables, "-D", r); delErr != nil {
					netlog.Warnf("failed to remove a NAT rule: %v", delErr)
				}
			}
			return err
		}
		added = append(added, rule)
	}
	netlog.Debugf("forwarding the new connections to %s to the guest", podIP)

	return nil
}

// iptablesNAT runs op (-C, -A or -D) with rule on the nat table.
func iptablesNAT(iptables, op string, rule []string) error {
	args := slices.Concat([]string{"--wait", "1", "-t", "nat", op}, rule)
	if out, err := exec.Command(iptables, args...).CombinedOutput(); err != nil {
		return fmt.Errorf("iptables %s failed: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (n StaticNetwork) NetworkSetup(uid uint32, gid uint32) (*UnikernelNetworkInfo, error) {
	newTapName := strings.ReplaceAll(DefaultTap, "X", "0")
	addTCRules := false
	redirectLink, err := discoverContainerIface()
	if err != nil {
		netlog.Errorf("failed to find container interface, (unikernel may have been spawned using ctr): %v", err)
		return nil, err
	}
	ifInfo, err := getInterfaceInfo(redirectLink.Attrs().Name)
	if err != nil {
		return nil, err
	}

	// Without the NAT rules, for example in a monitor that runs in its own
	// root filesystem without iptables, the guest gets the address of the
	// pod as before.
	iptables, err := exec.LookPath("iptables")
	if err == nil {
		err = addNATRules(iptables, redirectLink.Attrs().Name, ifInfo.IP)
	}
	if err != nil {
		netlog.Warnf("the guest gets the address of the pod and all its traffic: %v", err)
		return DynamicNetwork{}.NetworkSetup(uid, gid)
	}

	newTapDevice, err := networkSetup(newTapName, StaticIPAddr, redirectLink, addTCRules, uid, gid)
	if err != nil {
		return nil, err
	}
	return &UnikernelNetworkInfo{
		TapDevice: newTapDevice.Attrs().Name,
		EthDevice: Interface{
			IP:             constants.StaticNetworkUnikernelIP,
			DefaultGateway: constants.StaticNetworkTapIP,
			Mask:           staticMask,
			Interface:      redirectLink.Attrs().Name,
			MAC:            redirectLink.Attrs().HardwareAddr.String(),
			MTU:            ifInfo.MTU,
		},
	}, nil
}
