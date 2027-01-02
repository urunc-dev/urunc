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

package localdns

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/nftables"
	"github.com/google/nftables/binaryutil"
	"github.com/google/nftables/expr"
	"github.com/sirupsen/logrus"
	"github.com/vishvananda/netlink"
	"golang.org/x/sys/unix"
)

var dnslog = logrus.WithField("subsystem", "localdns")

const (
	// Default DNS port
	dnsPort = 53
)

type Guest struct {
	Tap  string // name of the tap device of the guest
	MAC  string // MAC address of the guest
	IP   string // IPv4 address of the guest
	Mask string // subnet mask of the guest, in dotted form
}

// sysctls are the kernel flags the forwarding needs in the container's network
// namespace. Both are read on lo, because the queries arrive there:
// route_localnet lets lo route them to 127.0.0.0/8, and accept_local lets it
// accept their source, the guest's address, which is the namespace's own.
var sysctls = map[string]string{
	"net.ipv4.conf.lo.route_localnet": "1",
	"net.ipv4.conf.lo.accept_local":   "1",
}

// Apply installs the forwarding of cfg for guest in the current network
// namespace.
func Apply(cfg Config, guest Guest) (err error) {
	guestIP, upstream, guestMAC, err := parseApplyArgs(cfg, guest)
	if err != nil {
		return err
	}
	// Find the resolver ports
	tcpPort, udpPort, err := resolverPorts(upstream)
	if err != nil {
		return err
	}
	tap, err := netlink.LinkByName(guest.Tap)
	if err != nil {
		return fmt.Errorf("failed to find the tap device %s: %w", guest.Tap, err)
	}
	lo, err := netlink.LinkByName("lo")
	if err != nil {
		return fmt.Errorf("failed to find lo: %w", err)
	}

	err = SetSysctls()
	if err != nil {
		return err
	}

	defer func() {
		if err != nil {
			err = errors.Join(err, Cleanup())
		}
	}()
	err = installNAT(guestIP, upstream, tcpPort, udpPort)
	if err != nil {
		return err
	}
	// The tap already has the ingress qdisc of urunc's redirect. lo needs a
	// clsact one, for its egress.
	err = netlink.QdiscReplace(clsact(lo))
	if err != nil {
		return fmt.Errorf("failed to add a clsact qdisc to lo: %w", err)
	}
	err = netlink.FilterReplace(tapToLo(tap, lo, guestIP))
	if err != nil {
		return fmt.Errorf("failed to redirect the queries from %s to lo: %w", guest.Tap, err)
	}
	err = netlink.FilterReplace(loToTap(lo, tap, guestIP, guestMAC))
	if err != nil {
		return fmt.Errorf("failed to redirect the replies from lo to %s: %w", guest.Tap, err)
	}

	dnslog.WithFields(logrus.Fields{
		"guestIP":  cfg.GuestIP,
		"upstream": cfg.Upstream,
		"tcpPort":  tcpPort,
		"udpPort":  udpPort,
	}).Debug("forwarding the guest's DNS to a loopback resolver")
	return nil
}

// Cleanup removes the forwarding from the current network namespace as the
// nftables table and the filter on lo. The filter on the tap goes away with
// the tap, and the sysctls with the namespace.
func Cleanup() error {
	return errors.Join(deleteNAT(), deleteLoFilter())
}

func parseApplyArgs(cfg Config, guest Guest) (net.IP, net.IP, net.HardwareAddr, error) {
	err := ValidateGuestIP(cfg.GuestIP)
	if err != nil {
		return nil, nil, nil, err
	}
	guestIP := net.ParseIP(cfg.GuestIP).To4()

	upstream := net.ParseIP(cfg.Upstream).To4()
	if upstream == nil || !upstream.IsLoopback() {
		return nil, nil, nil, fmt.Errorf("upstream resolver %q is not an IPv4 loopback address", cfg.Upstream)
	}

	guestMAC, err := net.ParseMAC(guest.MAC)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("invalid MAC address of the guest: %w", err)
	}

	// A guest sends to an address of its own subnet directly, looking for
	// it with ARP, instead of through its gateway and out of the tap.
	ip := net.ParseIP(guest.IP).To4()
	mask := net.IPMask(net.ParseIP(guest.Mask).To4())
	if ip != nil && mask != nil {
		subnet := net.IPNet{IP: ip.Mask(mask), Mask: mask}
		if subnet.Contains(guestIP) {
			return nil, nil, nil, fmt.Errorf("DNS server %s of the guest is in the subnet %s of the container", guestIP, subnet.String())
		}
	}

	return guestIP, upstream, guestMAC, nil
}

// SetSysctls sets the flags of the forwarding in the current network
// namespace through /proc/sys, leaving alone a flag that is set already.
func SetSysctls() error {
	for key, value := range sysctls {
		path := filepath.Join("/proc/sys", strings.ReplaceAll(key, ".", "/"))
		cur, err := os.ReadFile(path)
		if err == nil && strings.TrimSpace(string(cur)) == value {
			continue
		}
		err = os.WriteFile(path, []byte(value), 0o600)
		if err != nil {
			return fmt.Errorf("failed to set %s to %s: %w", key, value, err)
		}
	}
	return nil
}

func clsact(link netlink.Link) *netlink.Clsact {
	return &netlink.Clsact{
		QdiscAttrs: netlink.QdiscAttrs{
			LinkIndex: link.Attrs().Index,
			Handle:    netlink.MakeHandle(0xffff, 0),
			Parent:    netlink.HANDLE_CLSACT,
		},
	}
}

// tapToLo returns the filter that hands the queries of the guest to lo:
//
//	tc filter replace dev <tap> ingress protocol ip pref 100 handle 1 \
//		flower dst_ip <guestIP> \
//		action skbedit ptype host pipe \
//		action mirred ingress redirect dev lo
//
// The queries carry the MAC address of the guest's gateway, so ptype host
// marks them as addressed to this host, which they would not be otherwise.
func tapToLo(tap netlink.Link, lo netlink.Link, guestIP net.IP) *netlink.Flower {
	return &netlink.Flower{
		FilterAttrs: netlink.FilterAttrs{
			LinkIndex: tap.Attrs().Index,
			Parent:    netlink.MakeHandle(0xffff, 0),
			Priority:  100,
			Handle:    1,
			Protocol:  unix.ETH_P_IP,
		},
		DestIP: guestIP,
		Actions: []netlink.Action{
			&netlink.SkbEditAction{
				ActionAttrs: netlink.ActionAttrs{Action: netlink.TC_ACT_PIPE},
				PType:       uint16Ptr(unix.PACKET_HOST),
			},
			&netlink.MirredAction{
				ActionAttrs:  netlink.ActionAttrs{Action: netlink.TC_ACT_STOLEN},
				MirredAction: netlink.TCA_INGRESS_REDIR,
				Ifindex:      lo.Attrs().Index,
			},
		},
	}
}

// loToTap returns the filter that hands the replies of the resolver to the
// guest:
//
//	tc filter replace dev lo egress protocol ip pref 100 handle 1 \
//		flower src_ip <guestIP> \
//		action pedit ex munge eth dst set <guestMAC> pipe \
//		action mirred egress redirect dev <tap>
//
// The replies leave lo with its all-zero MAC address, which the guest would
// drop, so they get the guest's.
func loToTap(lo netlink.Link, tap netlink.Link, guestIP net.IP, guestMAC net.HardwareAddr) *netlink.Flower {
	return &netlink.Flower{
		FilterAttrs: loFilterAttrs(lo),
		SrcIP:       guestIP,
		Actions: []netlink.Action{
			&netlink.PeditAction{
				ActionAttrs: netlink.ActionAttrs{Action: netlink.TC_ACT_PIPE},
				DstMacAddr:  guestMAC,
			},
			&netlink.MirredAction{
				ActionAttrs:  netlink.ActionAttrs{Action: netlink.TC_ACT_STOLEN},
				MirredAction: netlink.TCA_EGRESS_REDIR,
				Ifindex:      tap.Attrs().Index,
			},
		},
	}
}

func loFilterAttrs(lo netlink.Link) netlink.FilterAttrs {
	return netlink.FilterAttrs{
		LinkIndex: lo.Attrs().Index,
		Parent:    netlink.HANDLE_MIN_EGRESS,
		Priority:  100,
		Handle:    1,
		Protocol:  unix.ETH_P_IP,
	}
}

// deleteLoFilter removes the filter of loToTap, and the clsact qdisc of lo if
// no other filter uses it.
func deleteLoFilter() error {
	lo, err := netlink.LinkByName("lo")
	if err != nil {
		return fmt.Errorf("failed to find lo: %w", err)
	}
	qdisc, err := findClsact(lo)
	if err != nil || qdisc == nil {
		return err
	}

	err = netlink.FilterDel(&netlink.Flower{FilterAttrs: loFilterAttrs(lo)})
	if err != nil && !errors.Is(err, unix.ENOENT) {
		return fmt.Errorf("failed to delete the filter on lo: %w", err)
	}

	for _, parent := range []uint32{netlink.HANDLE_MIN_INGRESS, netlink.HANDLE_MIN_EGRESS} {
		filters, listErr := netlink.FilterList(lo, parent)
		if listErr != nil {
			return fmt.Errorf("failed to list the filters on lo: %w", listErr)
		}
		if len(filters) > 0 {
			return nil
		}
	}
	err = netlink.QdiscDel(qdisc)
	if err != nil {
		return fmt.Errorf("failed to delete the clsact qdisc of lo: %w", err)
	}
	return nil
}

func findClsact(link netlink.Link) (netlink.Qdisc, error) {
	qdiscs, err := netlink.QdiscList(link)
	if err != nil {
		return nil, fmt.Errorf("failed to list the qdiscs of %s: %w", link.Attrs().Name, err)
	}
	for _, q := range qdiscs {
		if _, ok := q.(*netlink.Clsact); ok {
			return q, nil
		}
	}
	return nil, nil
}

func uint16Ptr(v uint16) *uint16 {
	return &v
}

// resolverPorts returns the TCP and UDP ports the resolver listens on at ip,
// in the current network namespace, as the kernel reports them over
// sock_diag.
func resolverPorts(ip net.IP) (uint16, uint16, error) {
	tcpSocks, err := netlink.SocketDiagTCP(unix.AF_INET)
	if err != nil {
		return 0, 0, fmt.Errorf("failed to list the TCP sockets: %w", err)
	}
	udpSocks, err := netlink.SocketDiagUDP(unix.AF_INET)
	if err != nil {
		return 0, 0, fmt.Errorf("failed to list the UDP sockets: %w", err)
	}

	tcpPort := listeningPort(tcpSocks, ip, netlink.TCP_LISTEN)
	// A UDP socket has no connection, so one that waits for any peer reports
	// the TCP_CLOSE state.
	udpPort := listeningPort(udpSocks, ip, netlink.TCP_CLOSE)
	if tcpPort == 0 || udpPort == 0 {
		return 0, 0, fmt.Errorf("no resolver listens on %s (tcp port %d, udp port %d)", ip, tcpPort, udpPort)
	}
	return tcpPort, udpPort, nil
}

// listeningPort returns the port of the sockets bound to ip in some given state.
// the first port the kernel list will win.
func listeningPort(socks []*netlink.Socket, ip net.IP, state uint8) uint16 {
	for _, s := range socks {
		if s.State != state || !s.ID.Source.Equal(ip) || !s.ID.Destination.IsUnspecified() {
			continue
		}
		return s.ID.SourcePort
	}
	return 0 // no one listens
}

// natTable is the nftables table of the forwarding. urunc owns it, so it can
// replace or remove it without touching the rules of anyone else.
const natTable = "urunc_dns"

// installNAT creates, in the current network namespace, the table that
// redirects the guest's queries to the resolver:
//
//	table ip urunc_dns {
//		chain prerouting {
//			type nat hook prerouting priority dstnat;
//			iifname "lo" ip daddr <guestIP> udp dport 53 dnat to <upstream>:<udpPort>
//			iifname "lo" ip daddr <guestIP> tcp dport 53 dnat to <upstream>:<tcpPort>
//		}
//	}
func installNAT(guestIP, upstream net.IP, tcpPort, udpPort uint16) error {
	conn, err := nftables.New()
	if err != nil {
		return fmt.Errorf("failed to connect to nftables: %w", err)
	}

	table := &nftables.Table{Name: natTable, Family: nftables.TableFamilyIPv4}
	// we could run in namespace that already has our table (e.g previous containers in same k8s pod)
	// this trick just make sure we cleanup things.
	conn.AddTable(table) // exists -> no-op or missing ->create it
	conn.DelTable(table) // we sure it is found -> delete it
	conn.AddTable(table) // create new empty table

	chain := conn.AddChain(&nftables.Chain{
		Name:     "prerouting",
		Table:    table,
		Type:     nftables.ChainTypeNAT,
		Hooknum:  nftables.ChainHookPrerouting,
		Priority: nftables.ChainPriorityNATDest,
	})
	conn.AddRule(&nftables.Rule{
		Table: table,
		Chain: chain,
		Exprs: dnatExprs(guestIP, unix.IPPROTO_UDP, upstream, udpPort),
	})
	conn.AddRule(&nftables.Rule{
		Table: table,
		Chain: chain,
		Exprs: dnatExprs(guestIP, unix.IPPROTO_TCP, upstream, tcpPort),
	})

	err = conn.Flush()
	if err != nil {
		return fmt.Errorf("failed to install the nftables table %s: %w", natTable, err)
	}
	return nil
}

// deleteNAT removes the table from the current network namespace, if it is there.
func deleteNAT() error {
	conn, err := nftables.New()
	if err != nil {
		return fmt.Errorf("failed to connect to nftables: %w", err)
	}

	table := &nftables.Table{Name: natTable, Family: nftables.TableFamilyIPv4}
	// Adding a table that exists is a no-op, so the deletion never fails.
	conn.AddTable(table)
	conn.DelTable(table)

	err = conn.Flush()
	if err != nil {
		return fmt.Errorf("failed to delete the nftables table %s: %w", natTable, err)
	}
	return nil
}

// dnatExprs returns the expressions of the rule as
// iifname "lo" ip daddr <guestIP> <proto> dport 53 dnat to <upstream>:<port>
func dnatExprs(guestIP net.IP, proto byte, upstream net.IP, port uint16) []expr.Any {
	return []expr.Any{
		// iifname "lo"
		&expr.Meta{Key: expr.MetaKeyIIFNAME, Register: 1},
		&expr.Cmp{Op: expr.CmpOpEq, Register: 1, Data: ifname("lo")},
		// ip daddr <guestIP>: 4 bytes at offset 16 of the IPv4 header
		&expr.Payload{DestRegister: 1, Base: expr.PayloadBaseNetworkHeader, Offset: 16, Len: 4},
		&expr.Cmp{Op: expr.CmpOpEq, Register: 1, Data: guestIP.To4()},
		// <proto>
		&expr.Meta{Key: expr.MetaKeyL4PROTO, Register: 1},
		&expr.Cmp{Op: expr.CmpOpEq, Register: 1, Data: []byte{proto}},
		// dport 53: 2 bytes at offset 2 of both the TCP and the UDP header
		&expr.Payload{DestRegister: 1, Base: expr.PayloadBaseTransportHeader, Offset: 2, Len: 2},
		&expr.Cmp{Op: expr.CmpOpEq, Register: 1, Data: binaryutil.BigEndian.PutUint16(dnsPort)},
		// dnat to <upstream>:<port>
		&expr.Immediate{Register: 1, Data: upstream.To4()},
		&expr.Immediate{Register: 2, Data: binaryutil.BigEndian.PutUint16(port)},
		&expr.NAT{
			Type:        expr.NATTypeDestNAT,
			Family:      unix.NFPROTO_IPV4,
			RegAddrMin:  1,
			RegProtoMin: 2,
		},
	}
}

// ifname returns an interface name as the kernel compares it
func ifname(name string) []byte {
	b := make([]byte, unix.IFNAMSIZ)
	copy(b, name)
	return b
}
