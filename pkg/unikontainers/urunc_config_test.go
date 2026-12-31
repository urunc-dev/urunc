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
	"os"
	"path/filepath"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urunc-dev/urunc/pkg/unikontainers/types"
)

// Constants for test configuration keys and values
const (
	testLibcontainerKey  = "urunc_config.runtime.libcontainer"
	testVAccelKey        = "urunc_config.runtime.vAccel"
	testQemuMemoryKey    = "urunc_config.monitors.qemu.default_memory_mb"
	testQemuVCPUsKey     = "urunc_config.monitors.qemu.default_vcpus"
	testQemuBinaryKey    = "urunc_config.monitors.qemu.binary_path"
	testQemuVhostKey     = "urunc_config.monitors.qemu.vhost"
	testHvtMemoryKey     = "urunc_config.monitors.hvt.default_memory_mb"
	testVirtiofsdPathKey = "urunc_config.extra_binaries.virtiofsd.path"
	testVirtiofsdOptsKey = "urunc_config.extra_binaries.virtiofsd.options"
	testVirtiofsdDefOpts = "--cache always --sandbox none"
	testBinOpts          = "opt1 opt2"
	testQemuBinaryPath   = "/usr/bin/qemu"
	testTimestampsPath   = "/var/log/urunc/timestamps.log"
)

func TestUruncConfigFromMap(t *testing.T) {
	t.Run("empty map returns default config", func(t *testing.T) {
		t.Parallel()
		cfgMap := map[string]string{}

		config := UruncConfigFromMap(cfgMap)

		assert.NotNil(t, config)
		assert.Equal(t, defaultMonitorsConfig(), config.Monitors)
		assert.Equal(t, defaultExtraBinConfig(), config.ExtraBins)
	})

	t.Run("single monitor with all fields", func(t *testing.T) {
		t.Parallel()
		cfgMap := map[string]string{
			testQemuMemoryKey: "512",
			testQemuVCPUsKey:  "2",
			testQemuBinaryKey: testQemuBinaryPath,
			testQemuVhostKey:  "true",
		}

		config := UruncConfigFromMap(cfgMap)

		assert.NotNil(t, config)
		assert.Contains(t, config.Monitors, "qemu")
		qemuConfig := config.Monitors["qemu"]
		assert.Equal(t, uint(512), qemuConfig.DefaultMemoryMB)
		assert.Equal(t, uint(2), qemuConfig.DefaultVCPUs)
		assert.Equal(t, testQemuBinaryPath, qemuConfig.BinaryPath)
		assert.True(t, qemuConfig.Vhost)
	})

	t.Run("multiple monitors", func(t *testing.T) {
		t.Parallel()
		cfgMap := map[string]string{
			testQemuMemoryKey: "512",
			testQemuVCPUsKey:  "2",
			"urunc_config.monitors.firecracker.default_memory_mb": "128",
			"urunc_config.monitors.firecracker.binary_path":       "/usr/bin/firecracker",
		}

		config := UruncConfigFromMap(cfgMap)

		assert.NotNil(t, config)
		assert.Contains(t, config.Monitors, "qemu")
		assert.Contains(t, config.Monitors, "firecracker")

		qemuConfig := config.Monitors["qemu"]
		assert.Equal(t, uint(512), qemuConfig.DefaultMemoryMB)
		assert.Equal(t, uint(2), qemuConfig.DefaultVCPUs)

		firecrackerConfig := config.Monitors["firecracker"]
		assert.Equal(t, uint(128), firecrackerConfig.DefaultMemoryMB)
		assert.Equal(t, "/usr/bin/firecracker", firecrackerConfig.BinaryPath)
	})

	t.Run("partial monitor config", func(t *testing.T) {
		t.Parallel()
		cfgMap := map[string]string{
			testHvtMemoryKey: "1024",
		}

		config := UruncConfigFromMap(cfgMap)

		assert.NotNil(t, config)
		assert.Contains(t, config.Monitors, "hvt")
		hvtConfig := config.Monitors["hvt"]
		assert.Equal(t, uint(1024), hvtConfig.DefaultMemoryMB)
		assert.Equal(t, uint(1), hvtConfig.DefaultVCPUs) // Default value for unset field
		assert.Equal(t, "", hvtConfig.BinaryPath)
	})

	t.Run("invalid or negative numeric values are ignored", func(t *testing.T) {
		t.Parallel()
		cfgMap := map[string]string{
			testQemuMemoryKey: "invalid",
			testQemuVCPUsKey:  "-5",
			testQemuBinaryKey: testQemuBinaryPath,
			"urunc_config.monitors.qemu.field.extra.parts": "invalid",
			testHvtMemoryKey: "512",
		}

		config := UruncConfigFromMap(cfgMap)

		assert.NotNil(t, config)
		assert.Contains(t, config.Monitors, "qemu")
		qemuConfig := config.Monitors["qemu"]
		assert.Equal(t, uint(256), qemuConfig.DefaultMemoryMB) // Default value for invalid input
		assert.Equal(t, uint(1), qemuConfig.DefaultVCPUs)      // Default value for negative input
		assert.Equal(t, testQemuBinaryPath, qemuConfig.BinaryPath)
		assert.Contains(t, config.Monitors, "hvt")
		hvtConfig := config.Monitors["hvt"]
		assert.Equal(t, uint(512), hvtConfig.DefaultMemoryMB)
	})

	t.Run("unknown monitor field is ignored", func(t *testing.T) {
		t.Parallel()
		cfgMap := map[string]string{
			"urunc_config.monitors.qemu.unknown_field": "value",
			testQemuMemoryKey:                          "512",
		}

		config := UruncConfigFromMap(cfgMap)

		assert.NotNil(t, config)
		qemuConfig := config.Monitors["qemu"]
		assert.Equal(t, uint(512), qemuConfig.DefaultMemoryMB)
	})

	t.Run("new monitor not in default config", func(t *testing.T) {
		t.Parallel()
		cfgMap := map[string]string{
			"urunc_config.monitors.custom.default_memory_mb": "2048",
			"urunc_config.monitors.custom.default_vcpus":     "4",
			"urunc_config.monitors.custom.binary_path":       "/custom/hypervisor",
		}

		config := UruncConfigFromMap(cfgMap)

		assert.NotNil(t, config)
		assert.Contains(t, config.Monitors, "custom")
		customConfig := config.Monitors["custom"]
		assert.Equal(t, uint(2048), customConfig.DefaultMemoryMB)
		assert.Equal(t, uint(4), customConfig.DefaultVCPUs)
		assert.Equal(t, "/custom/hypervisor", customConfig.BinaryPath)
	})

	t.Run("mixed valid and invalid entries", func(t *testing.T) {
		t.Parallel()
		cfgMap := map[string]string{
			testQemuMemoryKey:                         "512",
			"invalid.key.format":                      "ignored",
			"urunc_config.monitors.hvt.default_vcpus": "invalid_number",
			"urunc_config.monitors.spt.binary_path":   "/usr/bin/spt",
			"urunc_config.monitors":                   "malformed",
		}

		config := UruncConfigFromMap(cfgMap)

		assert.NotNil(t, config)

		// qemu should have memory set
		qemuConfig := config.Monitors["qemu"]
		assert.Equal(t, uint(512), qemuConfig.DefaultMemoryMB)

		// hvt should preserve default vcpus value due to invalid input
		hvtConfig := config.Monitors["hvt"]
		assert.Equal(t, uint(1), hvtConfig.DefaultVCPUs)

		// spt should have binary path set
		sptConfig := config.Monitors["spt"]
		assert.Equal(t, "/usr/bin/spt", sptConfig.BinaryPath)
	})

	t.Run("preserves default monitors not in map", func(t *testing.T) {
		t.Parallel()
		cfgMap := map[string]string{
			testQemuMemoryKey: "512",
		}

		config := UruncConfigFromMap(cfgMap)

		assert.NotNil(t, config)
		// Should still contain all default monitors
		assert.Contains(t, config.Monitors, "qemu")
		assert.Contains(t, config.Monitors, "hvt")
		assert.Contains(t, config.Monitors, "spt")
		assert.Contains(t, config.Monitors, "firecracker")

		// qemu should be modified
		qemuConfig := config.Monitors["qemu"]
		assert.Equal(t, uint(512), qemuConfig.DefaultMemoryMB)

		// others should have default values
		hvtConfig := config.Monitors["hvt"]
		assert.Equal(t, uint(256), hvtConfig.DefaultMemoryMB)
		assert.Equal(t, uint(1), hvtConfig.DefaultVCPUs)
	})

	t.Run("single extra binary with all fields", func(t *testing.T) {
		t.Parallel()
		cfgMap := map[string]string{
			testVirtiofsdPathKey: testQemuBinaryPath,
			testVirtiofsdOptsKey: testBinOpts,
		}

		config := UruncConfigFromMap(cfgMap)

		assert.NotNil(t, config)
		assert.Contains(t, config.ExtraBins, "virtiofsd")
		vfsConfig := config.ExtraBins["virtiofsd"]
		assert.Equal(t, testQemuBinaryPath, vfsConfig.Path)
		assert.Equal(t, testBinOpts, vfsConfig.Options)
	})

	t.Run("multiple extra binaries", func(t *testing.T) {
		t.Parallel()
		cfgMap := map[string]string{
			testVirtiofsdPathKey:                         testQemuBinaryPath,
			testVirtiofsdOptsKey:                         testBinOpts,
			"urunc_config.extra_binaries.binary.path":    "/path/to/bin",
			"urunc_config.extra_binaries.binary.options": "some opts",
		}

		config := UruncConfigFromMap(cfgMap)

		assert.NotNil(t, config)
		assert.Contains(t, config.ExtraBins, "virtiofsd")
		assert.Contains(t, config.ExtraBins, "binary")

		vfsConfig := config.ExtraBins["virtiofsd"]
		assert.Equal(t, testQemuBinaryPath, vfsConfig.Path)
		assert.Equal(t, testBinOpts, vfsConfig.Options)

		binConfig := config.ExtraBins["binary"]
		assert.Equal(t, "/path/to/bin", binConfig.Path)
		assert.Equal(t, "some opts", binConfig.Options)
	})

	t.Run("partial extra binary config", func(t *testing.T) {
		t.Parallel()
		cfgMap := map[string]string{
			testVirtiofsdPathKey: testQemuBinaryPath,
		}

		config := UruncConfigFromMap(cfgMap)

		assert.NotNil(t, config)
		assert.Contains(t, config.ExtraBins, "virtiofsd")
		vfsConfig := config.ExtraBins["virtiofsd"]
		assert.Equal(t, testQemuBinaryPath, vfsConfig.Path)
		assert.Equal(t, testVirtiofsdDefOpts, vfsConfig.Options)
	})

	t.Run("unknown extra binary config field is ignored", func(t *testing.T) {
		t.Parallel()
		cfgMap := map[string]string{
			testVirtiofsdPathKey: testQemuBinaryPath,
			"urunc_config.extra_binaries.virtiofsd.unknown_field": "value",
		}

		config := UruncConfigFromMap(cfgMap)

		assert.NotNil(t, config)
		assert.Contains(t, config.ExtraBins, "virtiofsd")
		vfsConfig := config.ExtraBins["virtiofsd"]
		assert.Equal(t, testQemuBinaryPath, vfsConfig.Path)
		assert.Equal(t, testVirtiofsdDefOpts, vfsConfig.Options)
	})

	t.Run("new unknown extra binary config", func(t *testing.T) {
		t.Parallel()
		cfgMap := map[string]string{
			"urunc_config.extra_binaries.custom.path":    "/custom/binary",
			"urunc_config.extra_binaries.custom.options": testBinOpts,
		}

		config := UruncConfigFromMap(cfgMap)

		assert.NotNil(t, config)
		assert.Contains(t, config.ExtraBins, "custom")
		cConfig := config.ExtraBins["custom"]
		assert.Equal(t, cfgMap["urunc_config.extra_binaries.custom.path"], cConfig.Path)
		assert.Equal(t, cfgMap["urunc_config.extra_binaries.custom.options"], cConfig.Options)
	})

	t.Run("preserves default extra binaries not in map", func(t *testing.T) {
		t.Parallel()
		cfgMap := map[string]string{
			"urunc_config.extra_binaries.custom.path":    "/custom/binary",
			"urunc_config.extra_binaries.custom.options": testBinOpts,
		}

		config := UruncConfigFromMap(cfgMap)

		assert.NotNil(t, config)
		// Should still contain all default extra binaries
		assert.Contains(t, config.ExtraBins, "virtiofsd")
		vfsConfig := config.ExtraBins["virtiofsd"]
		// Should have default values
		assert.Equal(t, "/usr/libexec/virtiofsd", vfsConfig.Path)
		assert.Equal(t, testVirtiofsdDefOpts, vfsConfig.Options)
	})

	t.Run("vhost false is parsed correctly", func(t *testing.T) {
		t.Parallel()
		cfgMap := map[string]string{
			testQemuMemoryKey: "512",
			testQemuVhostKey:  "false",
		}

		config := UruncConfigFromMap(cfgMap)

		assert.NotNil(t, config)
		qemuConfig := config.Monitors["qemu"]
		assert.False(t, qemuConfig.Vhost)
	})

	t.Run("invalid vhost value defaults to false", func(t *testing.T) {
		t.Parallel()
		cfgMap := map[string]string{
			testQemuMemoryKey: "512",
			testQemuVhostKey:  "invalid",
		}

		config := UruncConfigFromMap(cfgMap)

		assert.NotNil(t, config)
		qemuConfig := config.Monitors["qemu"]
		assert.False(t, qemuConfig.Vhost, "invalid vhost value should default to false")
	})

}

func TestUruncConfigMap(t *testing.T) {
	t.Run("default config produces expected map", func(t *testing.T) {
		t.Parallel()
		config := defaultUruncConfig()

		cfgMap := config.Map()

		assert.NotNil(t, cfgMap)

		// Check that all default monitors are in the map
		expectedKeys := []string{
			testQemuMemoryKey,
			testQemuVCPUsKey,
			testQemuBinaryKey,
			"urunc_config.monitors.hvt.default_memory_mb",
			"urunc_config.monitors.hvt.default_vcpus",
			"urunc_config.monitors.hvt.binary_path",
			"urunc_config.monitors.spt.default_memory_mb",
			"urunc_config.monitors.spt.default_vcpus",
			"urunc_config.monitors.spt.binary_path",
			"urunc_config.monitors.firecracker.default_memory_mb",
			"urunc_config.monitors.firecracker.default_vcpus",
			"urunc_config.monitors.firecracker.binary_path",
			testVirtiofsdPathKey,
			testVirtiofsdOptsKey,
		}

		for _, key := range expectedKeys {
			assert.Contains(t, cfgMap, key)
		}

		// Check default values
		assert.Equal(t, "256", cfgMap[testQemuMemoryKey])
		assert.Equal(t, "1", cfgMap[testQemuVCPUsKey])
		assert.Equal(t, "", cfgMap[testQemuBinaryKey])
		assert.Equal(t, "/usr/libexec/virtiofsd", cfgMap[testVirtiofsdPathKey])
		assert.Equal(t, testVirtiofsdDefOpts, cfgMap[testVirtiofsdOptsKey])
	})

	t.Run("custom config produces expected map", func(t *testing.T) {
		t.Parallel()
		config := &UruncConfig{
			Monitors: map[string]types.MonitorConfig{
				"custom": {
					DefaultMemoryMB: 2048,
					DefaultVCPUs:    4,
					BinaryPath:      "/custom/path",
				},
			},
			ExtraBins: map[string]types.ExtraBinConfig{
				"custom": {
					Path:    "/custom/path",
					Options: "some opts",
				},
			},
		}

		cfgMap := config.Map()

		assert.NotNil(t, cfgMap)
		assert.Equal(t, "2048", cfgMap["urunc_config.monitors.custom.default_memory_mb"])
		assert.Equal(t, "4", cfgMap["urunc_config.monitors.custom.default_vcpus"])
		assert.Equal(t, "/custom/path", cfgMap["urunc_config.monitors.custom.binary_path"])
		assert.Equal(t, config.ExtraBins["custom"].Path, cfgMap["urunc_config.extra_binaries.custom.path"])
		assert.Equal(t, config.ExtraBins["custom"].Options, cfgMap["urunc_config.extra_binaries.custom.options"])
	})

	t.Run("empty monitors map produces no monitor keys", func(t *testing.T) {
		t.Parallel()
		config := &UruncConfig{
			Monitors: map[string]types.MonitorConfig{},
		}

		cfgMap := config.Map()

		assert.NotNil(t, cfgMap)
		assert.Equal(t, map[string]string{testLibcontainerKey: "false", testVAccelKey: "false"}, cfgMap)
	})

	t.Run("empty extra binaries map produces no extra binary keys", func(t *testing.T) {
		t.Parallel()
		config := &UruncConfig{
			ExtraBins: map[string]types.ExtraBinConfig{},
		}

		cfgMap := config.Map()

		assert.NotNil(t, cfgMap)
		assert.Equal(t, map[string]string{testLibcontainerKey: "false", testVAccelKey: "false"}, cfgMap)
	})

	t.Run("vhost true is serialized correctly", func(t *testing.T) {
		t.Parallel()
		config := &UruncConfig{
			Monitors: map[string]types.MonitorConfig{
				"qemu": {
					DefaultMemoryMB: 512,
					DefaultVCPUs:    2,
					Vhost:           true,
				},
			},
			ExtraBins: map[string]types.ExtraBinConfig{},
		}

		cfgMap := config.Map()

		assert.Equal(t, "true", cfgMap[testQemuVhostKey])
	})
}

func TestDefaultConfigs(t *testing.T) {
	t.Run("defaultLogConfig", func(t *testing.T) {
		t.Parallel()
		config := defaultLogConfig()

		assert.Equal(t, "info", config.Level)
		assert.False(t, config.Syslog)
	})

	t.Run("defaultTimestampsConfig", func(t *testing.T) {
		t.Parallel()
		config := defaultTimestampsConfig()

		assert.False(t, config.Enabled)
		assert.Equal(t, testTimestampsPath, config.Destination)
	})

	t.Run("defaultMonitorsConfig", func(t *testing.T) {
		t.Parallel()
		config := defaultMonitorsConfig()

		assert.Len(t, config, 7)
		assert.Contains(t, config, "qemu")
		assert.Contains(t, config, "hvt")
		assert.Contains(t, config, "spt")
		assert.Contains(t, config, "firecracker")
		assert.Contains(t, config, "cloud-hypervisor")
		assert.Contains(t, config, "hyperlight-unikraft")
		assert.Contains(t, config, "hvi")

		// Check default values for each monitor
		for _, hvConfig := range config {
			assert.Equal(t, uint(256), hvConfig.DefaultMemoryMB)
			assert.Equal(t, uint(1), hvConfig.DefaultVCPUs)
			assert.Equal(t, "", hvConfig.BinaryPath)
			assert.False(t, hvConfig.Vhost, "vhost should be false by default")
		}
	})

	t.Run("defaultExtraBinConfig", func(t *testing.T) {
		t.Parallel()
		config := defaultExtraBinConfig()

		assert.Len(t, config, 1)
		assert.Contains(t, config, "virtiofsd")

		assert.Equal(t, "/usr/libexec/virtiofsd", config["virtiofsd"].Path)
		assert.Equal(t, testVirtiofsdDefOpts, config["virtiofsd"].Options)
	})

	t.Run("defaultUruncConfig", func(t *testing.T) {
		t.Parallel()
		config := defaultUruncConfig()

		assert.NotNil(t, config)
		assert.Equal(t, "info", config.Log.Level)
		assert.False(t, config.Log.Syslog)
		assert.False(t, config.Timestamps.Enabled)
		assert.Equal(t, testTimestampsPath, config.Timestamps.Destination)
		assert.False(t, config.Runtime.Libcontainer)
		assert.False(t, config.Runtime.VAccel)
		assert.Len(t, config.Monitors, 7)
		assert.Len(t, config.ExtraBins, 1)
	})

	t.Run("defaultLogMetricsConfig", func(t *testing.T) {
		t.Parallel()
		config := defaultLogMetricsConfig()

		assert.Equal(t, "info", config.Log.Level)
		assert.False(t, config.Log.Syslog)
		assert.False(t, config.Timestamps.Enabled)
		assert.Equal(t, testTimestampsPath, config.Timestamps.Destination)
	})
}

func writeTestConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("failed to write test config: %v", err)
	}

	return path
}

func TestLoadUruncConfig(t *testing.T) {
	t.Run("partial monitor section keeps default memory and vcpus", func(t *testing.T) {
		t.Parallel()
		path := writeTestConfig(t, `
[monitors.qemu]
path = "/opt/urunc/bin/qemu-system-x86_64"
data_files = ["/opt/urunc/share/qemu"]
`)
		config, err := LoadUruncConfig(path)
		assert.NoError(t, err)

		qemu := config.Monitors["qemu"]
		assert.Equal(t, defaultMonitorMemoryMB, qemu.DefaultMemoryMB)
		assert.Equal(t, defaultMonitorVCPUs, qemu.DefaultVCPUs)
		assert.Equal(t, "/opt/urunc/bin/qemu-system-x86_64", qemu.BinaryPath)
		assert.Equal(t, []string{"/opt/urunc/share/qemu"}, qemu.DataFiles)
	})

	t.Run("explicit values are honored", func(t *testing.T) {
		t.Parallel()
		path := writeTestConfig(t, `
[monitors.qemu]
default_memory_mb = 512
default_vcpus = 4
`)
		config, err := LoadUruncConfig(path)
		assert.NoError(t, err)

		qemu := config.Monitors["qemu"]
		assert.Equal(t, uint(512), qemu.DefaultMemoryMB)
		assert.Equal(t, uint(4), qemu.DefaultVCPUs)
	})

	t.Run("monitors absent from the file keep their defaults", func(t *testing.T) {
		t.Parallel()
		path := writeTestConfig(t, `
[monitors.qemu]
default_memory_mb = 512
`)
		config, err := LoadUruncConfig(path)
		assert.NoError(t, err)

		assert.Equal(t, uint(512), config.Monitors["qemu"].DefaultMemoryMB)
		assert.Equal(t, defaultMonitorMemoryMB, config.Monitors["hvt"].DefaultMemoryMB)
		assert.Equal(t, defaultMonitorVCPUs, config.Monitors["hvt"].DefaultVCPUs)
	})

	t.Run("custom monitor gets defaults for omitted fields", func(t *testing.T) {
		t.Parallel()
		path := writeTestConfig(t, `
[monitors.mon]
path = "/usr/bin/mon"
`)
		config, err := LoadUruncConfig(path)
		assert.NoError(t, err)

		mon := config.Monitors["mon"]
		assert.Equal(t, defaultMonitorMemoryMB, mon.DefaultMemoryMB)
		assert.Equal(t, defaultMonitorVCPUs, mon.DefaultVCPUs)
	})

	t.Run("paths must be absolute and clean", func(t *testing.T) {
		t.Parallel()
		// Every path field must hold absolute and clean paths.
		path := writeTestConfig(t, `
[monitors.qemu]
path = "/usr/local/bin/qemu-system-x86_64"
socket_path = "/run/urunc/qmp.sock"

[extra_binaries.virtiofsd]
path = "/usr/libexec/virtiofsd"
host_libs = ["/usr/lib"]
`)
		config, err := LoadUruncConfig(path)
		require.NoError(t, err)
		assert.Equal(t, "/usr/local/bin/qemu-system-x86_64", config.Monitors["qemu"].BinaryPath)
		assert.Equal(t, "/run/urunc/qmp.sock", config.Monitors["qemu"].SocketPath)
		assert.Equal(t, "/usr/libexec/virtiofsd", config.ExtraBins["virtiofsd"].Path)
		// An unset path is valid.
		assert.Empty(t, config.Monitors["hvt"].BinaryPath)

		invalid := map[string]string{
			"relative monitor path":   "[monitors.qemu]\npath = \"usr/bin/qemu-system-x86_64\"\n",
			"unclean monitor path":    "[monitors.qemu]\npath = \"/usr/local/bin/../bin/qemu-system-x86_64\"\n",
			"relative socket_path":    "[monitors.firecracker]\nsocket_path = \"api.sock\"\n",
			"unclean socket_path":     "[monitors.firecracker]\nsocket_path = \"/run/urunc//api.sock\"\n",
			"virtiofsd path with a /": "[extra_binaries.virtiofsd]\npath = \"/usr/libexec/virtiofsd/\"\n",
			"relative virtiofsd path": "[extra_binaries.virtiofsd]\npath = \"virtiofsd\"\n",
			"relative host library":   "[monitors.qemu]\nhost_libs = [\"usr/lib\"]\n",
			"host library with a /":   "[monitors.qemu]\nhost_libs = [\"/usr/lib/\"]\n",
			"empty host library":      "[monitors.qemu]\nhost_libs = [\"\"]\n",
			"virtiofsd host library":  "[extra_binaries.virtiofsd]\nhost_libs = [\"/usr//lib\"]\n",
			"relative data file":      "[monitors.qemu]\ndata_files = [\"bios-256k.bin\"]\n",
			"unclean data file":       "[monitors.qemu]\ndata_files = [\"/usr/share/qemu/../qemu\"]\n",
			// A monitor that no container uses is checked too.
			"unused monitor": "[monitors.spt]\npath = \"solo5-spt\"\n",
		}
		for name, content := range invalid {
			_, err := LoadUruncConfig(writeTestConfig(t, content))
			assert.ErrorContains(t, err, "is not an absolute and clean path", name)
		}
	})

	t.Run("every invalid path is reported", func(t *testing.T) {
		t.Parallel()
		path := writeTestConfig(t, `
[monitors.spt]
path = "solo5-spt"

[monitors.qemu]
path = "qemu-system-x86_64"

[monitors.firecracker]
path = "/usr/bin/firecracker"

[extra_binaries.virtiofsd]
path = "virtiofsd"
host_libs = ["/usr//lib"]
`)
		config, err := LoadUruncConfig(path)
		assert.Nil(t, config)
		assert.ErrorContains(t, err, `invalid monitor spt: path "solo5-spt" is not an absolute and clean path`)
		assert.ErrorContains(t, err, `invalid monitor qemu: path "qemu-system-x86_64" is not an absolute and clean path`)
		assert.ErrorContains(t, err, `invalid extra binary virtiofsd: path "virtiofsd" is not an absolute and clean path`)
		assert.ErrorContains(t, err, `invalid extra binary virtiofsd: host_libs "/usr//lib" is not an absolute and clean path`)
		assert.NotContains(t, err.Error(), "firecracker")
	})

	t.Run("missing file returns defaults", func(t *testing.T) {
		t.Parallel()
		config, err := LoadUruncConfig(filepath.Join(t.TempDir(), "does-not-exist.toml"))
		assert.NoError(t, err)
		assert.Equal(t, defaultMonitorsConfig(), config.Monitors)
	})

	t.Run("a file that can not be decoded fails", func(t *testing.T) {
		t.Parallel()
		// The defaults would silently replace every field of the file.
		invalid := map[string]string{
			"a table defined twice":     "[monitors.qemu]\npath = \"/usr/bin/qemu\"\n[monitors.qemu]\ndefault_vcpus = 2\n",
			"a field of the wrong type": "[monitors.qemu]\ndefault_vcpus = \"two\"\n",
		}
		for name, content := range invalid {
			config, err := LoadUruncConfig(writeTestConfig(t, content))
			assert.Error(t, err, name)
			assert.Nil(t, config, name)
		}
	})

	t.Run("data_path fails", func(t *testing.T) {
		t.Parallel()
		// The decoder would skip data_path and silently leave the monitor
		// without data files. Every monitor with data_path is reported.
		path := writeTestConfig(t, `
[monitors.qemu]
path = "/usr/bin/qemu-system-x86_64"
data_path = "/usr/share"

[monitors.mon]
data_path = ""

[monitors.firecracker]
path = "/usr/bin/firecracker"
`)
		config, err := LoadUruncConfig(path)
		assert.Nil(t, config)
		assert.ErrorContains(t, err, "invalid monitor qemu: data_path is replaced by data_files")
		assert.ErrorContains(t, err, "invalid monitor mon: data_path is replaced by data_files")
		assert.NotContains(t, err.Error(), "firecracker")
	})

	t.Run("vaccel stays disabled when the file does not mention it", func(t *testing.T) {
		t.Parallel()
		path := writeTestConfig(t, `
[monitors.qemu]
default_memory_mb = 512
`)
		config, err := LoadUruncConfig(path)
		assert.NoError(t, err)
		assert.False(t, config.Runtime.VAccel)
	})

	t.Run("vaccel can be enabled", func(t *testing.T) {
		t.Parallel()
		path := writeTestConfig(t, `
[runtime]
vAccel = true
`)
		config, err := LoadUruncConfig(path)
		assert.NoError(t, err)
		assert.True(t, config.Runtime.VAccel)
	})

	t.Run("partial extra binary section keeps default options", func(t *testing.T) {
		t.Parallel()
		path := writeTestConfig(t, `
[extra_binaries.virtiofsd]
path = "/opt/urunc/bin/virtiofsd"
`)
		config, err := LoadUruncConfig(path)
		assert.NoError(t, err)

		virtiofsd := config.ExtraBins["virtiofsd"]
		assert.Equal(t, "/opt/urunc/bin/virtiofsd", virtiofsd.Path)
		assert.Equal(t, defaultExtraBinConfig()["virtiofsd"].Options, virtiofsd.Options)
	})
	t.Run("host libraries are loaded but not stored", func(t *testing.T) {
		t.Parallel()
		path := writeTestConfig(t, `
[monitors.qemu]
host_libs = ["/lib", "/lib64", "/usr/lib"]

[extra_binaries.virtiofsd]
host_libs = ["/usr/lib"]
`)
		config, err := LoadUruncConfig(path)
		assert.NoError(t, err)
		assert.Equal(t, []string{"/lib", "/lib64", "/usr/lib"}, config.Monitors["qemu"].HostLibs)
		assert.Equal(t, []string{"/usr/lib"}, config.ExtraBins["virtiofsd"].HostLibs)
		assert.Nil(t, config.Monitors["hvt"].HostLibs)

		// Only create uses them, with the configuration from the file. So
		// neither state.json nor the monitor spec holds them.
		for key := range config.Map() {
			assert.NotContains(t, key, "host_libs")
		}
		monJSON, err := json.Marshal(config.Monitors["qemu"])
		require.NoError(t, err)
		assert.NotContains(t, string(monJSON), "HostLibs")
		binJSON, err := json.Marshal(config.ExtraBins["virtiofsd"])
		require.NoError(t, err)
		assert.NotContains(t, string(binJSON), "HostLibs")
	})
	t.Run("qemu data files are loaded but not stored", func(t *testing.T) {
		t.Parallel()
		path := writeTestConfig(t, `
[monitors.qemu]
data_files = ["/usr/share/qemu/bios-256k.bin", "/usr/share/qemu/kvmvapic.bin"]
`)
		config, err := LoadUruncConfig(path)
		assert.NoError(t, err)
		assert.Equal(t, []string{"/usr/share/qemu/bios-256k.bin", "/usr/share/qemu/kvmvapic.bin"}, config.Monitors["qemu"].DataFiles)
		assert.Nil(t, config.Monitors["hvt"].DataFiles)

		// Only create uses them, like the host libraries.
		for key := range config.Map() {
			assert.NotContains(t, key, "data_files")
		}
		monJSON, err := json.Marshal(config.Monitors["qemu"])
		require.NoError(t, err)
		assert.NotContains(t, string(monJSON), "DataFiles")
	})
}

// A typo in the config must not stop every container, so unknown keys and
// monitors only log a warning. The hook is global, so there is no t.Parallel.
func TestLoadUruncConfigWarnings(t *testing.T) {
	load := func(t *testing.T, content string) (*UruncConfig, []string, string) {
		hook := test.NewGlobal()
		t.Cleanup(hook.Reset)
		path := writeTestConfig(t, content)
		config, err := LoadUruncConfig(path)
		require.NoError(t, err)
		var warnings []string
		for _, entry := range hook.AllEntries() {
			assert.Equal(t, logrus.WarnLevel, entry.Level)
			warnings = append(warnings, entry.Message)
		}
		return config, warnings, path
	}

	t.Run("unknown key", func(t *testing.T) {
		config, warnings, path := load(t, "[monitors.spt]\ndefault_memory = 1024\n")
		assert.Equal(t, []string{`Unknown key "monitors.spt.default_memory" in urunc config ` + path + ` is ignored.`}, warnings)
		assert.Equal(t, defaultMonitorMemoryMB, config.Monitors["spt"].DefaultMemoryMB)
	})

	t.Run("misspelled section", func(t *testing.T) {
		config, warnings, path := load(t, "[monitor.spt]\npath = \"/usr/bin/solo5-spt\"\n")
		assert.ElementsMatch(t, []string{
			`Unknown key "monitor.spt" in urunc config ` + path + ` is ignored.`,
			`Unknown key "monitor.spt.path" in urunc config ` + path + ` is ignored.`,
		}, warnings)
		assert.Empty(t, config.Monitors["spt"].BinaryPath)
	})

	t.Run("unknown monitor", func(t *testing.T) {
		config, warnings, path := load(t, "[monitors.unknown]\npath = \"/usr/bin/qemu-system-x86_64\"\n")
		assert.Equal(t, []string{`Unknown monitor "unknown" in urunc config ` + path + ` is never used.`}, warnings)
		assert.Equal(t, defaultMonitorMemoryMB, config.Monitors["unknown"].DefaultMemoryMB)
		assert.Empty(t, config.Monitors["qemu"].BinaryPath)
	})

	t.Run("valid config", func(t *testing.T) {
		_, warnings, _ := load(t, `
[log]
level = "debug"
syslog = false

[timestamps]
enabled = false
destination = "/var/log/urunc/timestamps.log"

[runtime]
libcontainer = false
vAccel = false

[monitors.qemu]
default_memory_mb = 512
default_vcpus = 2
path = "/usr/bin/qemu-system-x86_64"
vhost = true
host_libs = ["/usr/lib"]
data_files = ["/usr/share/qemu"]

[monitors.firecracker]
socket_path = "/run/urunc/api.sock"

[extra_binaries.virtiofsd]
path = "/usr/libexec/virtiofsd"
options = "--cache always"
host_libs = ["/usr/lib"]
`)
		assert.Empty(t, warnings)
	})

	t.Run("data_path still fails without a warning", func(t *testing.T) {
		hook := test.NewGlobal()
		t.Cleanup(hook.Reset)
		_, err := LoadUruncConfig(writeTestConfig(t, "[monitors.qemu]\ndata_path = \"/usr/share\"\n"))
		assert.ErrorContains(t, err, "invalid monitor qemu: data_path is replaced by data_files")
		assert.Empty(t, hook.AllEntries())
	})
}

func TestCheckConfigPath(t *testing.T) {
	t.Parallel()
	valid := []string{
		"/",
		"/usr/bin/qemu-system-x86_64",
		"/run/urunc/qmp.sock",
	}
	for _, path := range valid {
		assert.NoError(t, checkConfigPath("path", path), path)
	}

	invalid := map[string]string{
		"empty":            "",
		"relative":         "usr/bin/qemu-system-x86_64",
		"dot relative":     "./qemu-system-x86_64",
		"with ..":          "/usr/local/bin/../bin/qemu-system-x86_64",
		"with .":           "/usr/./bin/qemu-system-x86_64",
		"with //":          "/usr//bin/qemu-system-x86_64",
		"trailing /":       "/usr/bin/qemu-system-x86_64/",
		"only a file name": "qemu-system-x86_64",
	}
	for name, path := range invalid {
		err := checkConfigPath("socket_path", path)
		assert.ErrorContains(t, err, "socket_path", name)
		assert.ErrorContains(t, err, "is not an absolute and clean path", name)
	}
}

func TestCheckMonitorPaths(t *testing.T) {
	t.Parallel()
	t.Run("unset paths are valid", func(t *testing.T) {
		t.Parallel()
		assert.NoError(t, checkMonitorPaths(types.MonitorConfig{}))
	})

	t.Run("absolute and clean paths are valid", func(t *testing.T) {
		t.Parallel()
		mon := types.MonitorConfig{
			BinaryPath: "/usr/bin/qemu-system-x86_64",
			SocketPath: "/run/urunc/qmp.sock",
			HostLibs:   []string{"/lib", "/usr/lib"},
		}
		assert.NoError(t, checkMonitorPaths(mon))
	})

	t.Run("the error names the invalid field", func(t *testing.T) {
		t.Parallel()
		err := checkMonitorPaths(types.MonitorConfig{BinaryPath: "qemu-system-x86_64"})
		assert.EqualError(t, err, `path "qemu-system-x86_64" is not an absolute and clean path`)

		mon := types.MonitorConfig{
			BinaryPath: "/usr/bin/qemu-system-x86_64",
			SocketPath: "qmp.sock",
		}
		err = checkMonitorPaths(mon)
		assert.EqualError(t, err, `socket_path "qmp.sock" is not an absolute and clean path`)

		mon.SocketPath = "/run/urunc/qmp.sock"
		mon.HostLibs = []string{"/lib", "/usr/lib/"}
		err = checkMonitorPaths(mon)
		assert.EqualError(t, err, `host_libs "/usr/lib/" is not an absolute and clean path`)
	})
}

// ParseLogMetricsConfig runs before logrus is configured. Anything it logs
// goes to stderr and breaks the JSON output of "urunc ps --format json".
func TestParseLogMetricsConfig(t *testing.T) {
	t.Run("missing file returns defaults and does not log", func(t *testing.T) {
		hook := test.NewGlobal()
		t.Cleanup(hook.Reset)

		cfg, err := ParseLogMetricsConfig(filepath.Join(t.TempDir(), "config.toml"))
		require.ErrorIs(t, err, os.ErrNotExist)
		assert.Equal(t, defaultLogMetricsConfig(), cfg)
		assert.Empty(t, hook.AllEntries())
	})

	t.Run("invalid file returns defaults and does not log", func(t *testing.T) {
		hook := test.NewGlobal()
		t.Cleanup(hook.Reset)

		path := filepath.Join(t.TempDir(), "config.toml")
		require.NoError(t, os.WriteFile(path, []byte("[log\n"), 0o600))
		cfg, err := ParseLogMetricsConfig(path)
		require.Error(t, err)
		assert.Equal(t, defaultLogMetricsConfig(), cfg)
		assert.Empty(t, hook.AllEntries())
	})

	t.Run("valid file", func(t *testing.T) {
		hook := test.NewGlobal()
		t.Cleanup(hook.Reset)

		path := filepath.Join(t.TempDir(), "config.toml")
		content := "[log]\nlevel = \"debug\"\nsyslog = true\n"
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
		cfg, err := ParseLogMetricsConfig(path)
		require.NoError(t, err)
		assert.Equal(t, UruncLog{Level: "debug", Syslog: true}, cfg.Log)
		assert.Empty(t, hook.AllEntries())
	})
}

// Note: these tests use t.Setenv and therefore must not call t.Parallel().
func TestResolveUruncConfigPath(t *testing.T) {
	t.Run("env var unset returns default path", func(t *testing.T) {
		t.Setenv(UruncConfigFileEnv, "")
		assert.Equal(t, UruncConfigPath, ResolveUruncConfigPath())
	})

	t.Run("env var set overrides the path", func(t *testing.T) {
		customPath := "/var/etc/urunc/config.toml"
		t.Setenv(UruncConfigFileEnv, customPath)
		assert.Equal(t, customPath, ResolveUruncConfigPath())
	})
}

func TestRuntimeLibcontainer(t *testing.T) {
	t.Run("absent from the config file defaults to false", func(t *testing.T) {
		t.Parallel()
		path := writeTestConfig(t, `
[monitors.qemu]
default_memory_mb = 512
`)
		config, err := LoadUruncConfig(path)
		assert.NoError(t, err)
		assert.False(t, config.Runtime.Libcontainer)
	})

	t.Run("libcontainer true is honored", func(t *testing.T) {
		t.Parallel()
		path := writeTestConfig(t, `
[runtime]
libcontainer = true
`)

		config, err := LoadUruncConfig(path)
		assert.NoError(t, err)
		assert.True(t, config.Runtime.Libcontainer)
	})

	t.Run("libcontainer false is honored", func(t *testing.T) {
		t.Parallel()
		path := writeTestConfig(t, `
[runtime]
libcontainer = false
`)

		config, err := LoadUruncConfig(path)
		assert.NoError(t, err)
		assert.False(t, config.Runtime.Libcontainer)
	})

	t.Run("survives the round trip through state.json annotations", func(t *testing.T) {
		t.Parallel()
		path := writeTestConfig(t, `
[runtime]
libcontainer = true
`)

		config, err := LoadUruncConfig(path)
		assert.NoError(t, err)

		cfgMap := config.Map()
		assert.Equal(t, "true", cfgMap[testLibcontainerKey])

		assert.True(t, UruncConfigFromMap(cfgMap).Runtime.Libcontainer)
	})

	t.Run("absent annotation defaults to false", func(t *testing.T) {
		t.Parallel()
		assert.False(t, UruncConfigFromMap(map[string]string{}).Runtime.Libcontainer)
	})

	t.Run("malformed annotation falls back to false", func(t *testing.T) {
		t.Parallel()
		cfgMap := map[string]string{testLibcontainerKey: "notBool"}

		assert.False(t, UruncConfigFromMap(cfgMap).Runtime.Libcontainer)
	})
}
