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
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/vishvananda/netlink"
)

const testGuestIP = "192.168.100.100"

func TestDetect(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		resolvConf string
		canForward bool
		server     string
		fwd        *Config
	}{
		{
			name:       "docker user-defined network",
			resolvConf: "nameserver 127.0.0.11\nsearch .\noptions edns0 trust-ad ndots:0\n# ExtServers: [8.8.8.8]\n",
			canForward: true,
			server:     testGuestIP,
			fwd:        &Config{GuestIP: testGuestIP, Upstream: "127.0.0.11"},
		},
		{
			name:       "loopback first falls back to the next public one",
			resolvConf: "nameserver 127.0.0.53\nnameserver 1.1.1.1\nnameserver 8.8.8.8\n",
			canForward: true,
			server:     testGuestIP,
			fwd:        &Config{GuestIP: testGuestIP, Upstream: "127.0.0.53", Fallback: "1.1.1.1"},
		},
		{
			name:       "public first is used as is",
			resolvConf: "nameserver 10.96.0.10\nnameserver 127.0.0.11\n",
			canForward: true,
			server:     "10.96.0.10",
		},
		{
			name:       "no forwarding skips the loopback one",
			resolvConf: "nameserver 127.0.0.11\nnameserver 1.1.1.1\n",
			canForward: false,
			server:     "1.1.1.1",
		},
		{
			name:       "no forwarding and only loopback",
			resolvConf: "nameserver 127.0.0.11\n",
			canForward: false,
			server:     "",
		},
		{
			name:       "IPv6 and malformed entries are skipped",
			resolvConf: "nameserver ::1\nnameserver fd00::1\nnameserver\nnameserver bogus\nnameserver 127.0.0.11\n", //nolint:dupword
			canForward: true,
			server:     testGuestIP,
			fwd:        &Config{GuestIP: testGuestIP, Upstream: "127.0.0.11"},
		},
		{
			name:       "commented nameserver is ignored",
			resolvConf: "# nameserver 127.0.0.11\nnameserver 9.9.9.9\n",
			canForward: true,
			server:     "9.9.9.9",
		},
		{
			name:       "no nameserver",
			resolvConf: "search example.com\n",
			canForward: true,
			server:     "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			server, fwd := Detect([]byte(tc.resolvConf), testGuestIP, tc.canForward)
			assert.Equal(t, tc.server, server)
			assert.Equal(t, tc.fwd, fwd)
		})
	}
}

func TestValidateGuestIP(t *testing.T) {
	t.Parallel()
	for _, ip := range []string{testGuestIP, "10.255.255.254", "198.18.0.53"} {
		assert.NoError(t, ValidateGuestIP(ip), ip)
	}
	for _, ip := range []string{"", "bogus", "fd00::53", "127.0.0.11", "0.0.0.0", "224.0.0.53", "169.254.1.1", "255.255.255.255"} {
		assert.Error(t, ValidateGuestIP(ip), ip)
	}
}

func testSocket(state uint8, src string, sport uint16, dst string) *netlink.Socket {
	return &netlink.Socket{
		State: state,
		ID: netlink.SocketID{
			Source:      net.ParseIP(src),
			SourcePort:  sport,
			Destination: net.ParseIP(dst),
		},
	}
}

func TestListeningPort(t *testing.T) {
	t.Parallel()
	resolver := net.ParseIP("127.0.0.11")

	tests := []struct {
		name  string
		socks []*netlink.Socket
		state uint8
		port  uint16
	}{
		{
			name: "docker's random port",
			socks: []*netlink.Socket{
				testSocket(netlink.TCP_LISTEN, "0.0.0.0", 8080, "0.0.0.0"),
				testSocket(netlink.TCP_LISTEN, "127.0.0.11", 41235, "0.0.0.0"),
			},
			state: netlink.TCP_LISTEN,
			port:  41235,
		},
		{
			name: "first listener wins",
			socks: []*netlink.Socket{
				testSocket(netlink.TCP_CLOSE, "127.0.0.11", 60000, "0.0.0.0"),
				testSocket(netlink.TCP_CLOSE, "127.0.0.11", 53, "0.0.0.0"),
			},
			state: netlink.TCP_CLOSE,
			port:  60000,
		},
		{
			name: "connected, other state or other address are skipped",
			socks: []*netlink.Socket{
				testSocket(netlink.TCP_ESTABLISHED, "127.0.0.11", 41235, "127.0.0.1"),
				testSocket(netlink.TCP_LISTEN, "127.0.0.11", 41236, "127.0.0.1"),
				testSocket(netlink.TCP_LISTEN, "127.0.0.1", 41237, "0.0.0.0"),
			},
			state: netlink.TCP_LISTEN,
			port:  0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.port, listeningPort(tc.socks, resolver, tc.state))
		})
	}
}

func TestIfname(t *testing.T) {
	t.Parallel()
	name := ifname("lo")
	assert.Len(t, name, 16)
	assert.Equal(t, []byte{'l', 'o', 0}, name[:3])
}

func TestGuestResolvConf(t *testing.T) {
	t.Parallel()
	cfg := Config{GuestIP: testGuestIP, Upstream: "127.0.0.11"}
	in := "nameserver 127.0.0.11\nnameserver 1.1.1.1\nsearch .\noptions ndots:0\n"

	out := GuestResolvConf([]byte(in), cfg)

	assert.Equal(t, "nameserver "+testGuestIP+"\nnameserver 1.1.1.1\nsearch .\noptions ndots:0\n", string(out))
}
