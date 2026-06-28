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

// Package localdns lets a guest behind a tap use a DNS resolver on the
// loopback of the container's network namespace, such as Docker's embedded
// resolver at 127.0.0.11, which the guest can not reach by itself: inside the
// guest, 127.0.0.0/8 is its own loopback. The guest gets a virtual IPv4 DNS
// server instead, and its queries are steered to the resolver:
//
//	query: guest → tap ─(tc: redirect to lo)→ lo ─(nftables: DNAT)→ resolver
//	reply: resolver → lo ─(conntrack: undo the DNAT; tc: set the guest's MAC, redirect)→ tap → guest
//
// Detect runs at container creation, where resolv.conf is readable. Apply
// runs in the container's network namespace once the tap exists, over netlink
// only, so it also works after a pivot into a rootfs without host binaries.
package localdns

import (
	"fmt"
	"net"
	"strings"
)

// Config describes the forwarding of a guest's DNS queries to a resolver on
// the loopback of the container's network namespace.
type Config struct {
	// GuestIP is the virtual IPv4 address the guest uses as its DNS server.
	GuestIP string `json:"guestIP"`
	// Upstream is the loopback IPv4 address the resolver listens on.
	Upstream string `json:"upstream"`
	// Fallback is the DNS server for the guest if the forwarding can not be
	// applied
	Fallback string `json:"fallback,omitempty"`
}

// Detect returns the DNS server & bridge config of a guest from resolv.conf.
// It will one of three states:-
// 1- If first nameserver is a public one or no nameservers at all: return it and no bridge
// 2- if first nameserver is a loopback but canForward is false (e.g host network): return public one and no bridge
// 3- if first nameserver is a loopback and we canForward: return virtual DNS server and bridge config
func Detect(resolvConf []byte, guestIP string, canForward bool) (string, *Config) {
	first, public := nameservers(resolvConf)
	if first == nil || !first.IsLoopback() {
		return ipString(first), nil
	}

	fallback := ipString(public)
	if !canForward {
		return fallback, nil
	}

	cfg := &Config{
		GuestIP:  guestIP, // virtual DNS server
		Upstream: first.String(),
		Fallback: fallback,
	}
	return cfg.GuestIP, cfg
}

// GuestResolvConf returns resolv.conf for a guest that reads it from its
// rootfs, such as Linux: the nameserver of cfg.Upstream becomes cfg.GuestIP,
// and every other line stays, so the guest still falls back to the next one.
func GuestResolvConf(resolvConf []byte, cfg Config) []byte {
	lines := strings.Split(string(resolvConf), "\n")
	for i, line := range lines {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "nameserver" && fields[1] == cfg.Upstream {
			lines[i] = "nameserver " + cfg.GuestIP
			break
		}
	}
	return []byte(strings.Join(lines, "\n"))
}

// ValidateGuestIP checks that IP can serve as the virtual DNS server of the guest
// It has to be:-
// 1- Unicast address that guest can send to
// 2- Outside guest Subnet
func ValidateGuestIP(ip string) error {
	addr := net.ParseIP(ip).To4()
	if addr == nil {
		return fmt.Errorf("%q is not an IPv4 address", ip)
	}
	if addr.IsLoopback() || addr.IsUnspecified() || addr.IsMulticast() ||
		addr.IsLinkLocalUnicast() || addr.Equal(net.IPv4bcast) {
		return fmt.Errorf("%s can not be the DNS server of a guest: it must be a routable unicast address", ip)
	}
	return nil
}

// nameservers returns the first IPv4 nameserver of resolv.conf and the first
// non-loopback one. other lines are skipped
func nameservers(resolvConf []byte) (net.IP, net.IP) {
	var first net.IP
	for line := range strings.SplitSeq(string(resolvConf), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] != "nameserver" {
			continue
		}
		ip := net.ParseIP(fields[1]).To4()
		if ip == nil {
			continue
		}
		if first == nil {
			first = ip
		}
		if !ip.IsLoopback() {
			return first, ip
		}
	}
	return first, nil
}

func ipString(ip net.IP) string {
	if ip == nil {
		return ""
	}
	return ip.String()
}
