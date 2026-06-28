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
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/urunc-dev/urunc/internal/fuzzseed"
	"github.com/urunc-dev/urunc/pkg/unikontainers/types"
)

// FuzzUruncConfigFromMap builds the urunc config from arbitrary state.json annotations.
func FuzzUruncConfigFromMap(f *testing.F) {
	// Every field but vAccel, each with its own value, and a runtime key that only differs in case.
	fuzzseed.Add(f, []byte(`{"`+libcontainerKey+`":"1","urunc_config.runtime.vaccel":"true",`+
		`"urunc_config.monitors.qemu.default_memory_mb":"512","urunc_config.monitors.qemu.default_vcpus":"2",`+
		`"urunc_config.monitors.qemu.binary_path":"/usr/bin/qemu",`+
		`"urunc_config.monitors.qemu.socket_path":"/run/qemu.sock","urunc_config.monitors.qemu.vhost":"true",`+
		`"urunc_config.extra_binaries.virtiofsd.path":"/bin/virtiofsd","urunc_config.extra_binaries.virtiofsd.options":"--cache never"}`))
	// vAccel, values that keep the default (numbers below 1, bad bools), a number over 32 bits, an empty
	// value, and keys that only look like urunc config keys or name a field that does not exist.
	fuzzseed.Add(f, []byte(`{"`+vaccelKey+`":"true","`+libcontainerKey+`":"yes","urunc_config.monitors.spt.vhost":"yes",`+
		`"urunc_config.monitors.hvt.default_memory_mb":"0","urunc_config.monitors.hvt.default_vcpus":"0",`+
		`"urunc_config.monitors.spt.default_memory_mb":"-4","urunc_config.monitors.spt.default_vcpus":"-4",`+
		`"urunc_config.monitors.firecracker.default_memory_mb":"8589934592",`+
		`"urunc_config.monitors.qemu.default_vcpus.extra":"8","x.monitors.qemu.default_vcpus":"8",`+
		`"urunc_config.monitors.qemu.vhost_net":"true","urunc_config.monitors.new.bogus":"1",`+
		`"urunc_config.extra_binaries.virtiofsd.path.extra":"/bin/other","x.extra_binaries.virtiofsd.path":"/bin/other",`+
		`"urunc_config.extra_binaries.virtiofsd.option":"--x","urunc_config.extra_binaries.virtiofsd.path":""}`))

	f.Fuzz(func(t *testing.T, data []byte) {
		var annotations map[string]string
		if json.Unmarshal(data, &annotations) != nil {
			return
		}
		wantMons, wantBins := wantFromMap(annotations)
		cfg := UruncConfigFromMap(annotations)

		// The runtime options are on only for a value strconv accepts as true. An invalid
		// value keeps the default, and every bool defaults to false, so the parse error can be dropped.
		for key, got := range map[string]bool{libcontainerKey: cfg.Runtime.Libcontainer, vaccelKey: cfg.Runtime.VAccel} {
			if want, _ := strconv.ParseBool(annotations[key]); got != want {
				t.Fatalf("%s is %v for %q", key, got, annotations[key])
			}
		}

		// The parsed entries are exactly the expected ones. A key with an unknown field
		// still adds an empty entry, as the parser does today.
		if !reflect.DeepEqual(cfg.Monitors, wantMons) {
			t.Fatalf("monitors are %+v, want %+v", cfg.Monitors, wantMons)
		}
		if !reflect.DeepEqual(cfg.ExtraBins, wantBins) {
			t.Fatalf("extra binaries are %+v, want %+v", cfg.ExtraBins, wantBins)
		}

		out := cfg.Map()
		checkMapKeys(t, cfg, out)

		// Writing the config out and reading it again changes nothing.
		if again := UruncConfigFromMap(out); !reflect.DeepEqual(again, cfg) {
			t.Fatalf("round trip changed the config:\n%+v\n%+v", cfg, again)
		}
	})
}

// wantFromMap returns the defaults with every valid field of the annotations applied.
// A number below 1 or a bad bool keeps the default.
func wantFromMap(annotations map[string]string) (wantMons map[string]types.MonitorConfig, wantBins map[string]types.ExtraBinConfig) {
	wantMons, wantBins = defaultMonitorsConfig(), defaultExtraBinConfig()
	for key, val := range annotations {
		parts := strings.Split(key, ".")
		if len(parts) != 4 || parts[0] != "urunc_config" {
			continue
		}
		name, field := parts[2], parts[3]
		n, err := strconv.Atoi(val)
		positive := err == nil && n > 0
		switch parts[1] {
		case "monitors":
			mon := wantMons[name]
			switch field {
			case "default_memory_mb":
				if positive {
					mon.DefaultMemoryMB = uint(n)
				}
			case "default_vcpus":
				if positive {
					mon.DefaultVCPUs = uint(n)
				}
			case "binary_path":
				mon.BinaryPath = val
			case "socket_path":
				mon.SocketPath = val
			case "vhost":
				if b, err := strconv.ParseBool(val); err == nil {
					mon.Vhost = b
				}
			}
			wantMons[name] = mon
		case "extra_binaries":
			bin := wantBins[name]
			switch field {
			case "path":
				bin.Path = val
			case "options":
				bin.Options = val
			}
			wantBins[name] = bin
		}
	}
	return wantMons, wantBins
}

// checkMapKeys checks that Map writes every key, empty values too, and no other. A spec annotation
// sits in state.json next to these keys, so a skipped one could be set by the annotation instead.
func checkMapKeys(t *testing.T, cfg *UruncConfig, out map[string]string) {
	t.Helper()
	keys := []string{libcontainerKey, vaccelKey, dnsResolverIPKey}
	for name := range cfg.Monitors {
		for _, field := range []string{"default_memory_mb", "default_vcpus", "binary_path", "vhost", "socket_path"} {
			keys = append(keys, "urunc_config.monitors."+name+"."+field)
		}
	}
	for name := range cfg.ExtraBins {
		keys = append(keys, "urunc_config.extra_binaries."+name+".path", "urunc_config.extra_binaries."+name+".options")
	}
	for _, key := range keys {
		if _, ok := out[key]; !ok {
			t.Fatalf("Map has no %s", key)
		}
	}
	if len(out) != len(keys) {
		t.Fatalf("Map has %d keys, want %d", len(out), len(keys))
	}
}
