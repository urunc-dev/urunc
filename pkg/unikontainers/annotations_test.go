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
	"bytes"
	"encoding/base64"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/opencontainers/runtime-spec/specs-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urunc-dev/urunc/pkg/unikontainers/hypervisors"
	"github.com/urunc-dev/urunc/pkg/unikontainers/internal/confinedfd"
	"github.com/urunc-dev/urunc/pkg/unikontainers/unikernels"
	"golang.org/x/sys/unix"
)

func TestGetConfigFromSpec(t *testing.T) {
	t.Run("get config from spec success", func(t *testing.T) {
		t.Parallel()
		spec := &specs.Spec{
			Annotations: map[string]string{
				annotType:            "type1",
				annotBinary:          "binary1",
				annotHypervisor:      "hypervisor1",
				annotInitrd:          "initrd1",
				annotSnapshot:        "snapshot1",
				annotBlock:           "block1",
				annotBlockMntPoint:   "point1",
				annotMountRootfs:     "true",
				annotNetDev:          "management",
				annotBlkDev:          "database",
				annotHyperlightPorts: "8080",
				annotAdvertiseDNS:    "true",
			},
		}

		expectedConfig := &UnikernelConfig{
			UnikernelBinary: "binary1",
			UnikernelType:   "type1",
			Hypervisor:      "hypervisor1",
			Initrd:          "initrd1",
			Snapshot:        "snapshot1",
			Block:           "block1",
			BlkMntPoint:     "point1",
			MountRootfs:     "true",
			NetDev:          "management",
			BlkDev:          "database",
			HyperlightPorts: "8080",
			AdvertiseDNS:    "true",
		}

		config := getConfigFromSpec(spec)
		assert.Equal(t, expectedConfig, config, "Expected config to match")
		err := config.validate()
		assert.NoError(t, err, "Expected a full config to be valid")
	})

	t.Run("get config from spec with empty annotations", func(t *testing.T) {
		t.Parallel()
		spec := &specs.Spec{
			Annotations: map[string]string{},
		}
		config := getConfigFromSpec(spec)
		assert.NotNil(t, config, "Expected config to be non-nil even with empty annotations")
		err := config.validate()
		assert.Error(t, err, "Expected validation to fail for an empty config")
		assert.ErrorContains(t, err, annotType, "Expected error to mention missing type field")
	})

	t.Run("get config from spec with partial (invalid) annotations", func(t *testing.T) {
		t.Parallel()
		spec := &specs.Spec{
			Annotations: map[string]string{
				annotType: "type1",
			},
		}

		expectedConfig := &UnikernelConfig{
			UnikernelType: "type1",
		}

		config := getConfigFromSpec(spec)
		assert.Equal(t, expectedConfig, config, "Expected partial config to match")
		err := config.validate()
		assert.Error(t, err, "Expected validation to fail for a partial config")
		assert.ErrorContains(t, err, annotHypervisor, "Expected error to mention missing hypervisor field")
	})
}

func TestGetConfigFromJSON(t *testing.T) {
	t.Run("get config from json success", func(t *testing.T) {
		t.Parallel()
		// Create a temporary directory
		tempDir := t.TempDir()

		// Create a valid urunc.json file
		expectedConfig := &UnikernelConfig{
			UnikernelBinary: "binary1",
			UnikernelType:   "type1",
			Hypervisor:      "hypervisor1",
			Initrd:          "initrd1",
			Block:           "block1",
			BlkMntPoint:     "point1",
			MountRootfs:     "true",
		}
		configData, err := json.Marshal(expectedConfig)
		assert.NoError(t, err)

		rootfsDir := filepath.Join(tempDir, rootfsDirName)
		err = os.Mkdir(rootfsDir, 0755)
		assert.NoError(t, err)

		configPath := filepath.Join(rootfsDir, uruncJSONFilename)
		err = os.WriteFile(configPath, configData, 0600)
		assert.NoError(t, err)

		// Call the function
		config, err := getConfigFromJSON(rootfsDir)
		assert.NoError(t, err, "Expected no error in getting config from JSON")
		assert.Equal(t, expectedConfig, config, "Expected config to match")
	})

	t.Run("get config from json file not found", func(t *testing.T) {
		t.Parallel()
		// Call the function with a missing urunc.json file
		_, err := getConfigFromJSON(t.TempDir())
		assert.ErrorIs(t, err, os.ErrNotExist, "Expected an error for missing "+
			uruncJSONFilename+" file")
		assert.ErrorIs(t, err, ErrNotUnikernel)
	})

	t.Run("get config from json is directory", func(t *testing.T) {
		t.Parallel()
		// Create a directory instead of a urunc.json file
		rootfsDir := t.TempDir()
		err := os.Mkdir(filepath.Join(rootfsDir, uruncJSONFilename), 0755)
		assert.NoError(t, err)

		_, err = getConfigFromJSON(rootfsDir)
		assert.ErrorIs(t, err, confinedfd.ErrNotRegular, "Expected an error for "+uruncJSONFilename+" being a directory")
		assert.NotErrorIs(t, err, ErrNotUnikernel)
	})

	// The image controls urunc.json. A FIFO must fail at once instead of
	// blocking.
	t.Run("get config from json is FIFO", func(t *testing.T) {
		t.Parallel()
		rootfsDir := t.TempDir()
		err := unix.Mkfifo(filepath.Join(rootfsDir, uruncJSONFilename), 0o600)
		require.NoError(t, err)

		_, err = getConfigFromJSON(rootfsDir)
		assert.ErrorIs(t, err, confinedfd.ErrNotRegular)
		assert.NotErrorIs(t, err, ErrNotUnikernel)
	})

	// A symlink at urunc.json resolves inside the rootfs.
	t.Run("get config from json stays inside rootfs", func(t *testing.T) {
		t.Parallel()
		tmp := t.TempDir()
		rootfsDir := filepath.Join(tmp, rootfsDirName)
		require.NoError(t, os.Mkdir(rootfsDir, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(tmp, "outside.json"), []byte(`{}`), 0o600))
		require.NoError(t, os.Symlink("../outside.json", filepath.Join(rootfsDir, uruncJSONFilename)))

		_, err := getConfigFromJSON(rootfsDir)
		assert.ErrorIs(t, err, os.ErrNotExist)
		assert.ErrorIs(t, err, ErrNotUnikernel)
	})

	t.Run("get config from json size limit", func(t *testing.T) {
		t.Parallel()
		rootfsDir := t.TempDir()
		configPath := filepath.Join(rootfsDir, uruncJSONFilename)

		// A valid JSON object padded with spaces to exactly the limit.
		atLimit := append([]byte(`{}`), bytes.Repeat([]byte(" "), maxUruncJSONSize-2)...)
		require.NoError(t, os.WriteFile(configPath, atLimit, 0o600))
		_, err := getConfigFromJSON(rootfsDir)
		assert.NoError(t, err, "Expected a file at the limit to pass")

		require.NoError(t, os.WriteFile(configPath, append(atLimit, ' '), 0o600))
		_, err = getConfigFromJSON(rootfsDir)
		assert.ErrorContains(t, err, "larger than")
		assert.NotErrorIs(t, err, ErrNotUnikernel)
	})

	t.Run("get config from invalid JSON", func(t *testing.T) {
		t.Parallel()
		// Create a temporary directory
		tempDir := t.TempDir()

		// Create an invalid urunc.json file
		rootfsDir := filepath.Join(tempDir, rootfsDirName)
		err := os.Mkdir(rootfsDir, 0755)
		assert.NoError(t, err)

		configPath := filepath.Join(rootfsDir, uruncJSONFilename)
		err = os.WriteFile(configPath, []byte("invalid json"), 0600)
		assert.NoError(t, err)

		// Call the function
		_, err = getConfigFromJSON(rootfsDir)
		assert.Error(t, err, "Expected an error for invalid "+uruncJSONFilename+" file")
		assert.Contains(t, err.Error(), "invalid character", "Expected specific error message")
		assert.NotErrorIs(t, err, ErrNotUnikernel)
	})

	// Only a missing urunc.json hands the container to runc. Any other
	// failure aborts the create, so a host problem does not turn a unikernel
	// container into a runc one either.
	t.Run("get config from json host errors", func(t *testing.T) {
		t.Parallel()
		tmp := t.TempDir()
		notDir := filepath.Join(tmp, "file")
		require.NoError(t, os.WriteFile(notDir, nil, 0o600))
		loop := filepath.Join(tmp, "loop")
		require.NoError(t, os.Mkdir(loop, 0o755))
		require.NoError(t, os.Symlink(uruncJSONFilename, filepath.Join(loop, uruncJSONFilename)))

		for _, rootfsDir := range []string{filepath.Join(tmp, "missing"), notDir, loop} {
			_, err := getConfigFromJSON(rootfsDir)
			assert.Error(t, err, rootfsDir)
			assert.NotErrorIs(t, err, ErrNotUnikernel, rootfsDir)
		}

		spec := &specs.Spec{Root: &specs.Root{Path: "missing"}}
		_, err := GetUnikernelConfig(tmp, spec)
		assert.Error(t, err)
		assert.NotErrorIs(t, err, ErrNotUnikernel)
	})
}

func TestDecode(t *testing.T) {
	t.Run("decode success", func(t *testing.T) {
		t.Parallel()
		// Prepare the encoded values
		encodedHypervisor := base64.StdEncoding.EncodeToString([]byte("testHypervisor"))
		encodedType := base64.StdEncoding.EncodeToString([]byte("testType"))
		encodedBinary := base64.StdEncoding.EncodeToString([]byte("testBinary"))
		encodedInitrd := base64.StdEncoding.EncodeToString([]byte("testInitrd"))
		encodedSnapshot := base64.StdEncoding.EncodeToString([]byte("testSnapshot"))
		encodedPorts := base64.StdEncoding.EncodeToString([]byte("8080,9000-9100"))

		config := &UnikernelConfig{
			Hypervisor:      encodedHypervisor,
			UnikernelType:   encodedType,
			UnikernelBinary: encodedBinary,
			Initrd:          encodedInitrd,
			Snapshot:        encodedSnapshot,
			HyperlightPorts: encodedPorts,
		}

		// Call the decode method
		err := config.decode()

		// Assert that no error occurred and the values are decoded correctly
		assert.NoError(t, err)
		assert.Equal(t, "testHypervisor", config.Hypervisor)
		assert.Equal(t, "testType", config.UnikernelType)
		assert.Equal(t, "testBinary", config.UnikernelBinary)
		assert.Equal(t, "testInitrd", config.Initrd)
		assert.Equal(t, "testSnapshot", config.Snapshot)
		assert.Equal(t, "8080,9000-9100", config.HyperlightPorts)
	})

	t.Run("decode invalid base64", func(t *testing.T) {
		t.Parallel()
		// Prepare invalid base64 values
		invalidBase64 := "invalid-base64"

		config := &UnikernelConfig{
			Hypervisor:      invalidBase64,
			UnikernelType:   invalidBase64,
			UnikernelBinary: invalidBase64,
			Initrd:          invalidBase64,
		}
		// Call the decode method and expect an error
		err := config.decode()

		// Assert that an error occurred
		assert.Error(t, err)
	})
}

func TestMap(t *testing.T) {
	t.Run("unikernelConfig map success", func(t *testing.T) {
		t.Parallel()
		config := &UnikernelConfig{
			UnikernelBinary: "binary_value",
			UnikernelType:   "type_value",
			Hypervisor:      "hypervisor_value",
			Initrd:          "initrd_value",
			Snapshot:        "snapshot_value",
			Block:           "block_value",
			BlkMntPoint:     "point_value",
			MountRootfs:     "false",
			NetDev:          "netdev_value",
			BlkDev:          "blkdev_value",
			HyperlightPorts: "443",
			AdvertiseDNS:    "true",
			VAccel:          "vsock",
			RPCAddress:      "vsock://2:1234",
		}
		expectedMap := map[string]string{
			annotType:            "type_value",
			annotHypervisor:      "hypervisor_value",
			annotBinary:          "binary_value",
			annotInitrd:          "initrd_value",
			annotSnapshot:        "snapshot_value",
			annotBlock:           "block_value",
			annotBlockMntPoint:   "point_value",
			annotMountRootfs:     "false",
			annotNetDev:          "netdev_value",
			annotBlkDev:          "blkdev_value",
			annotHyperlightPorts: "443",
			annotVAccel:          "vsock",
			annotRPCAddress:      "vsock://2:1234",
			annotAdvertiseDNS:    "true",
		}
		resultMap := config.Map()
		assert.Equal(t, expectedMap, resultMap)
	})
	t.Run("unikernelConfig map empty fields", func(t *testing.T) {
		t.Parallel()
		config := &UnikernelConfig{
			UnikernelBinary: "",
			UnikernelType:   "",
			Hypervisor:      "",
			Initrd:          "",
			Block:           "",
			BlkMntPoint:     "",
			MountRootfs:     "",
		}
		expectedMap := map[string]string{}
		resultMap := config.Map()
		assert.Equal(t, expectedMap, resultMap)
	})
	t.Run("unikernelConfig map partial fields", func(t *testing.T) {
		t.Parallel()
		config := &UnikernelConfig{
			UnikernelBinary: "binary_value",
			UnikernelType:   "",
			Hypervisor:      "",
			Initrd:          "initrd_value",
			Block:           "",
			BlkMntPoint:     "point_value",
			MountRootfs:     "0",
		}
		expectedMap := map[string]string{
			annotBinary:        "binary_value",
			annotInitrd:        "initrd_value",
			annotBlockMntPoint: "point_value",
			annotMountRootfs:   "0",
		}
		resultMap := config.Map()
		assert.Equal(t, expectedMap, resultMap)
	})

	t.Run("unikernelConfig map no fields", func(t *testing.T) {
		t.Parallel()
		config := &UnikernelConfig{}
		expectedMap := map[string]string{}
		resultMap := config.Map()
		assert.Equal(t, expectedMap, resultMap)
	})
}

// validAnnots returns the minimum set of annotations that validateValues
// accepts. The tests below override single entries to check a specific value.
func validAnnots() map[string]string {
	return map[string]string{
		annotType:       unikernels.UnikraftUnikernel,
		annotHypervisor: string(hypervisors.QemuVmm),
		annotBinary:     "/unikernel/app.unikraft",
	}
}

// validateAnnots runs validateValues over the given annotations, going
// through the same spec parsing that GetUnikernelConfig performs.
func validateAnnots(annots map[string]string) error {
	spec := &specs.Spec{Annotations: annots}

	return getConfigFromSpec(spec).validateValues()
}

// validateWith runs validateValues over the valid set, with key set to val.
func validateWith(key string, val string) error {
	annots := validAnnots()
	annots[key] = val

	return validateAnnots(annots)
}

func TestValidateValues(t *testing.T) {
	accepted := []struct {
		name string
		key  string
		val  string
	}{
		{"path with dots and dashes", annotBinary, "/unikernel/app-v2.0_x86_64.hvt"},
		{"relative path", annotBinary, "unikernel/app"},
		{"block image", annotBlock, "/data/block.img"},
		{"absolute mountpoint", annotBlockMntPoint, "/"},
		{"relative mountpoint", annotBlockMntPoint, "relative/path"},
		{"free form version", annotVersion, "not.a.version"},
		{"empty version", annotVersion, ""},
		{"solo5 device", annotNetDev, "management"},
		{"empty solo5 device", annotNetDev, ""},
		{"empty mountRootfs", annotMountRootfs, ""},
		{"advertise DNS enabled", annotAdvertiseDNS, "true"},
		{"advertise DNS enabled with 1", annotAdvertiseDNS, "1"},
	}

	for _, tc := range accepted {
		t.Run("accepts "+tc.name, func(t *testing.T) {
			t.Parallel()
			err := validateWith(tc.key, tc.val)
			assert.NoError(t, err, "Expected %s=%q to be accepted", tc.key, tc.val)
		})
	}

	rejected := []struct {
		name string
		key  string
		val  string
	}{
		{"non boolean mountRootfs", annotMountRootfs, "yes"},
		{"non boolean advertise DNS", annotAdvertiseDNS, "yes"},
		{"current directory binary", annotBinary, "."},
		{"current directory mountpoint", annotBlockMntPoint, "."},
		{"root binary", annotBinary, "/"},
		{"root initrd", annotInitrd, "/"},
		{"root block", annotBlock, "/"},
		{"path to parent", annotBinary, "../up"},
		{"path with a leading dash", annotBinary, "-rf"},
		{"unclean mountpoint", annotBlockMntPoint, "/mnt/../data"},
		{"path with a parent reference", annotInitrd, "/unikernel/../../data"},
		{"unclean path", annotInitrd, "/unikernel/./initrd"},
		{"path with a trailing slash", annotBlock, "/data/block.img/"},
		{"mountpoint with spaces", annotBlockMntPoint, "/mnt/my data"},
		{"multi word path", annotBinary, "hello there"},
		{"path with a semicolon", annotBinary, "/bin/a;b"},
		{"path with a backtick", annotBlock, "/x/`a`"},
		{"path with a comma", annotBlock, "/data/block.img,readonly=on"},
		{"path with an equals sign", annotBinary, "/unikernel/app=x"},
		{"path with a plus sign", annotBinary, "/unikernel/app+v2"},
		{"path with a colon", annotInitrd, "/unikernel/initrd:1"},
		{"solo5 device with whitespace", annotNetDev, "net 0"},
		{"solo5 device with a dash", annotNetDev, "net-0"},
		{"solo5 device with an underscore", annotBlkDev, "blk_0"},
	}

	for _, tc := range rejected {
		t.Run("rejects "+tc.name, func(t *testing.T) {
			t.Parallel()
			err := validateWith(tc.key, tc.val)
			assert.Error(t, err, "Expected %s=%q to be rejected", tc.key, tc.val)
			assert.ErrorContains(t, err, tc.key, "Expected error to mention the annotation")
		})
	}

	t.Run("ignores the entries which are not urunc annotations", func(t *testing.T) {
		t.Parallel()
		annots := validAnnots()
		annots["urunc_config.monitors.qemu.default_vcpus"] = "2"
		annots["urunc_config.monitors.qemu.vhost"] = "yes"
		annots[annotCRICntrName] = "user container"
		annots["com.urunc.internal.rootfs.params"] = `{"Type":"block","Path":"/block.img"}`
		annots["com.urunc.unikernel.unknownAnnotation"] = "some value"

		err := validateAnnots(annots)
		assert.NoError(t, err, "Expected non urunc annotations to be ignored")
	})
}

// TestValidateValuesLength checks the length cap on the path and version values.
func TestValidateValuesLength(t *testing.T) {
	t.Run("accepts a path at the limit", func(t *testing.T) {
		t.Parallel()
		// A valid absolute path of exactly maxAnnotationValueLen bytes.
		val := "/" + strings.Repeat("a", maxAnnotationValueLen-1)
		err := validateWith(annotBinary, val)
		assert.NoError(t, err, "Expected a path at the length limit to be accepted")
	})

	t.Run("rejects an overlong path", func(t *testing.T) {
		t.Parallel()
		val := "/" + strings.Repeat("a", maxAnnotationValueLen)
		err := validateWith(annotBinary, val)
		assert.Error(t, err, "Expected an overlong path to be rejected")
		assert.ErrorContains(t, err, annotBinary, "Expected error to mention the annotation")
	})

	t.Run("rejects an overlong version", func(t *testing.T) {
		t.Parallel()
		val := strings.Repeat("1", maxAnnotationValueLen+1)
		err := validateWith(annotVersion, val)
		assert.Error(t, err, "Expected an overlong version to be rejected")
		assert.ErrorContains(t, err, annotVersion, "Expected error to mention the annotation")
	})

	t.Run("rejects an overlong rpc address", func(t *testing.T) {
		t.Parallel()
		annots := validAnnots()
		annots[annotVAccel] = "vsock"
		annots[annotRPCAddress] = "vsock://2:" + strings.Repeat("1", maxAnnotationValueLen)
		err := validateAnnots(annots)
		assert.Error(t, err, "Expected an overlong rpc address to be rejected")
		assert.ErrorContains(t, err, annotRPCAddress, "Expected error to mention the annotation")
	})
}

// TestValidateValuesGuestMonitorPairs checks that every declared guest and
// monitor combination is accepted, while unknown or mismatched ones are not.
func TestValidateValuesGuestMonitorPairs(t *testing.T) {
	for pair := range supportedGuestMonitorPairs {
		t.Run("accepts "+string(pair.monitor)+" with "+pair.guest, func(t *testing.T) {
			t.Parallel()
			annots := validAnnots()
			annots[annotHypervisor] = string(pair.monitor)
			annots[annotType] = pair.guest

			err := validateAnnots(annots)
			assert.NoError(t, err, "Expected a supported guest monitor pair to be accepted")
		})
	}

	rejected := []struct {
		name       string
		hypervisor string
		guest      string
	}{
		{"uppercase monitor", "QEMU", unikernels.UnikraftUnikernel},
		{"padded monitor", " qemu", unikernels.UnikraftUnikernel},
		{"unknown monitor", "bhyve", unikernels.UnikraftUnikernel},
		{"capitalized guest", string(hypervisors.QemuVmm), "Unikraft"},
		{"unknown guest", string(hypervisors.QemuVmm), "glueOS"},
		{"mirage on firecracker", string(hypervisors.FirecrackerVmm), unikernels.MirageUnikernel},
		{"rumprun on qemu", string(hypervisors.QemuVmm), unikernels.RumprunUnikernel},
		{"mewz on hvt", string(hypervisors.HvtVmm), unikernels.MewzUnikernel},
		{"hedge is not implemented", string(hypervisors.HedgeVmm), unikernels.UnikraftUnikernel},
	}

	for _, tc := range rejected {
		t.Run("rejects "+tc.name, func(t *testing.T) {
			t.Parallel()
			annots := validAnnots()
			annots[annotHypervisor] = tc.hypervisor
			annots[annotType] = tc.guest

			err := validateAnnots(annots)
			assert.Error(t, err, "Expected %s with %s to be rejected", tc.hypervisor, tc.guest)
			assert.ErrorContains(t, err, tc.hypervisor, "Expected error to mention the monitor")
			assert.ErrorContains(t, err, tc.guest, "Expected error to mention the guest")
		})
	}
}

func TestValidateValuesVAccel(t *testing.T) {
	// vAccelAnnots returns a valid set for the given monitor, with the vAccel
	// annotations set to the given values.
	vAccelAnnots := func(monitor hypervisors.VmmType, vAccel string, address string) map[string]string {
		annots := validAnnots()
		annots[annotHypervisor] = string(monitor)
		annots[annotType] = unikernels.LinuxUnikernel
		if vAccel != "" {
			annots[annotVAccel] = vAccel
		}
		if address != "" {
			annots[annotRPCAddress] = address
		}

		return annots
	}

	accepted := []struct {
		name    string
		monitor hypervisors.VmmType
		address string
	}{
		{"qemu vsock address", hypervisors.QemuVmm, "vsock://2:1234"},
		{"qemu lowest port", hypervisors.QemuVmm, "vsock://2:1"},
		{"qemu highest port", hypervisors.QemuVmm, "vsock://2:65535"},
		{"firecracker unix address", hypervisors.FirecrackerVmm, "unix:///tmp/vaccel.sock_1234"},
		{"firecracker nested directory", hypervisors.FirecrackerVmm, "unix:///var/run/urunc/vaccel.sock_5678"},
		{"firecracker directory with a dash", hypervisors.FirecrackerVmm, "unix:///run/my-vaccel_dir/vaccel.sock_1"},
	}

	for _, tc := range accepted {
		t.Run("accepts "+tc.name, func(t *testing.T) {
			t.Parallel()
			err := validateAnnots(vAccelAnnots(tc.monitor, "vsock", tc.address))
			assert.NoError(t, err, "Expected %s to be accepted for %s", tc.address, tc.monitor)
		})
	}

	rejected := []struct {
		name    string
		monitor hypervisors.VmmType
		vAccel  string
		address string
	}{
		{"unknown vAccel type", hypervisors.QemuVmm, "vSock", "vsock://2:1234"},
		{"empty vAccel type", hypervisors.QemuVmm, " ", "vsock://2:1234"},
		{"missing address", hypervisors.QemuVmm, "vsock", ""},
		{"monitor without vaccel support", hypervisors.CloudHypervisorVmm, "vsock", "vsock://2:1234"},
		{"wrong cid", hypervisors.QemuVmm, "vsock", "vsock://3:1234"},
		{"port zero", hypervisors.QemuVmm, "vsock", "vsock://2:0"},
		{"port out of range", hypervisors.QemuVmm, "vsock", "vsock://2:65536"},
		{"port with leading zero", hypervisors.QemuVmm, "vsock", "vsock://2:01234"},
		{"overlong port", hypervisors.QemuVmm, "vsock", "vsock://2:99999999999"},
		{"missing port", hypervisors.QemuVmm, "vsock", "vsock://2:"},
		{"garbage address", hypervisors.QemuVmm, "vsock", "vsock://invalid"},
		{"firecracker address on qemu", hypervisors.QemuVmm, "vsock", "unix:///tmp/vaccel.sock_1234"},
		{"qemu address on firecracker", hypervisors.FirecrackerVmm, "vsock", "vsock://2:1234"},
		{"wrong socket name", hypervisors.FirecrackerVmm, "vsock", "unix:///tmp/test.sock"},
		{"relative socket directory", hypervisors.FirecrackerVmm, "vsock", "unix://tmp/vaccel.sock_1"},
		{"empty socket directory", hypervisors.FirecrackerVmm, "vsock", "unix:///vaccel.sock_1"},
		{"socket directory with a parent reference", hypervisors.FirecrackerVmm, "vsock", "unix:///tmp/../other/vaccel.sock_1"},
		{"socket directory with a dot element", hypervisors.FirecrackerVmm, "vsock", "unix:///tmp/./vaccel.sock_1"},
		{"socket directory with whitespace", hypervisors.FirecrackerVmm, "vsock", "unix:///tmp/my dir/vaccel.sock_1"},
		{"socket directory with a semicolon", hypervisors.FirecrackerVmm, "vsock", "unix:///tmp/a;b/vaccel.sock_1"},
		{"socket directory with a double slash", hypervisors.FirecrackerVmm, "vsock", "unix:///tmp//vaccel.sock_1"},
	}

	for _, tc := range rejected {
		t.Run("rejects "+tc.name, func(t *testing.T) {
			t.Parallel()
			err := validateAnnots(vAccelAnnots(tc.monitor, tc.vAccel, tc.address))
			assert.Error(t, err, "Expected %s to be rejected for %s", tc.address, tc.monitor)
		})
	}

	t.Run("accepts an absent vAccel", func(t *testing.T) {
		t.Parallel()
		err := validateAnnots(vAccelAnnots(hypervisors.QemuVmm, "", ""))
		assert.NoError(t, err, "Expected no error without the vAccel annotations")
	})

	t.Run("rejects an address without vAccel", func(t *testing.T) {
		t.Parallel()
		err := validateAnnots(vAccelAnnots(hypervisors.QemuVmm, "", "vsock://2:1234"))
		assert.Error(t, err, "Expected an rpc address without vAccel to be rejected")
		assert.ErrorContains(t, err, annotVAccel, "Expected error to mention the annotation")
	})

	// vAccel is only supported through the annotations of the spec. A urunc.json
	// must not be able to enable it.
	t.Run("ignores the vAccel entries of urunc.json", func(t *testing.T) {
		t.Parallel()
		jsonConf := map[string]string{
			annotType:       base64.StdEncoding.EncodeToString([]byte(unikernels.UnikraftUnikernel)),
			annotHypervisor: base64.StdEncoding.EncodeToString([]byte(hypervisors.QemuVmm)),
			annotBinary:     base64.StdEncoding.EncodeToString([]byte("/unikernel/app")),
			annotVAccel:     base64.StdEncoding.EncodeToString([]byte("vsock")),
			annotRPCAddress: base64.StdEncoding.EncodeToString([]byte("vsock://2:1234")),
		}
		configData, err := json.Marshal(jsonConf)
		assert.NoError(t, err)

		rootfsDir := filepath.Join(t.TempDir(), rootfsDirName)
		err = os.Mkdir(rootfsDir, 0755)
		assert.NoError(t, err)
		err = os.WriteFile(filepath.Join(rootfsDir, uruncJSONFilename), configData, 0600)
		assert.NoError(t, err)

		conf, err := getConfigFromJSON(rootfsDir)
		assert.NoError(t, err)
		assert.Empty(t, conf.VAccel, "Expected urunc.json not to set vAccel")
		assert.Empty(t, conf.RPCAddress, "Expected urunc.json not to set the rpc address")
	})
}

// GetUnikernelConfig must still read the vAccel annotations from the spec when
// the rest of the config comes from urunc.json. Otherwise a runtime supplied
// --annotation com.urunc.unikernel.vAccel would be silently lost for images
// configured through urunc.json.
func TestGetUnikernelConfigVAccelFromJSONFallback(t *testing.T) {
	t.Parallel()

	jsonConf := map[string]string{
		annotType:       base64.StdEncoding.EncodeToString([]byte(unikernels.LinuxUnikernel)),
		annotHypervisor: base64.StdEncoding.EncodeToString([]byte(hypervisors.QemuVmm)),
		annotBinary:     base64.StdEncoding.EncodeToString([]byte("/unikernel/app")),
	}
	configData, err := json.Marshal(jsonConf)
	assert.NoError(t, err)

	bundle := t.TempDir()
	rootfsDir := filepath.Join(bundle, rootfsDirName)
	err = os.Mkdir(rootfsDir, 0755)
	assert.NoError(t, err)
	err = os.WriteFile(filepath.Join(rootfsDir, uruncJSONFilename), configData, 0600)
	assert.NoError(t, err)

	// The spec lacks the mandatory urunc annotations, so GetUnikernelConfig
	// falls back to urunc.json. The runtime still supplies vAccel through the
	// spec annotations though, and those must reach the resolved config.
	spec := &specs.Spec{
		Root: &specs.Root{Path: rootfsDirName},
		Annotations: map[string]string{
			annotVAccel:     "vsock",
			annotRPCAddress: "vsock://2:1234",
		},
	}

	conf, err := GetUnikernelConfig(bundle, spec)
	assert.NoError(t, err)
	assert.Equal(t, "vsock", conf.VAccel, "Expected vAccel to be read from the spec")
	assert.Equal(t, "vsock://2:1234", conf.RPCAddress, "Expected the rpc address to be read from the spec")
}

// GetUnikernelConfig must read the ports annotation from the spec when the
// rest of the config comes from urunc.json, as a docker image's does: the
// ports are the deployment's choice, so a runtime supplied --annotation
// replaces what the image says, and the image's value stands without one.
func TestGetUnikernelConfigHyperlightPortsFromJSONFallback(t *testing.T) {
	t.Parallel()

	writeJSONBundle := func(t *testing.T, ports string) string {
		t.Helper()
		jsonConf := map[string]string{
			annotType:       base64.StdEncoding.EncodeToString([]byte(unikernels.UnikraftUnikernel)),
			annotHypervisor: base64.StdEncoding.EncodeToString([]byte(hypervisors.HyperlightVmm)),
			annotInitrd:     base64.StdEncoding.EncodeToString([]byte("/unikernel/initrd.cpio")),
		}
		if ports != "" {
			jsonConf[annotHyperlightPorts] = base64.StdEncoding.EncodeToString([]byte(ports))
		}
		configData, err := json.Marshal(jsonConf)
		assert.NoError(t, err)

		bundle := t.TempDir()
		rootfsDir := filepath.Join(bundle, rootfsDirName)
		err = os.Mkdir(rootfsDir, 0755)
		assert.NoError(t, err)
		err = os.WriteFile(filepath.Join(rootfsDir, uruncJSONFilename), configData, 0600)
		assert.NoError(t, err)
		return bundle
	}

	t.Run("the spec annotation replaces the ports of urunc.json", func(t *testing.T) {
		t.Parallel()
		bundle := writeJSONBundle(t, "8080")
		spec := &specs.Spec{
			Root:        &specs.Root{Path: rootfsDirName},
			Annotations: map[string]string{annotHyperlightPorts: "9000-9100"},
		}

		conf, err := GetUnikernelConfig(bundle, spec)
		assert.NoError(t, err)
		assert.Equal(t, "9000-9100", conf.HyperlightPorts, "Expected the ports to be read from the spec")
	})

	t.Run("the ports of urunc.json stand without a spec annotation", func(t *testing.T) {
		t.Parallel()
		bundle := writeJSONBundle(t, "8080")
		spec := &specs.Spec{
			Root:        &specs.Root{Path: rootfsDirName},
			Annotations: map[string]string{},
		}

		conf, err := GetUnikernelConfig(bundle, spec)
		assert.NoError(t, err)
		assert.Equal(t, "8080", conf.HyperlightPorts, "Expected the ports to be read from urunc.json")
	})

	t.Run("no ports anywhere leaves the guest to any port", func(t *testing.T) {
		t.Parallel()
		bundle := writeJSONBundle(t, "")
		spec := &specs.Spec{
			Root:        &specs.Root{Path: rootfsDirName},
			Annotations: map[string]string{},
		}

		conf, err := GetUnikernelConfig(bundle, spec)
		assert.NoError(t, err)
		assert.Empty(t, conf.HyperlightPorts, "Expected no ports restriction")
	})
}

// The largest urunc.json that validateValues accepts must stay within
// maxUruncJSONSize. Every value here has the longest length that
// validateValues accepts for its field. A longer limit, a longer guest or
// monitor name, or a new field therefore fails this test instead of an image.
func TestGetConfigFromJSONLargestValidFile(t *testing.T) {
	t.Parallel()

	var guest, monitor string
	for pair := range supportedGuestMonitorPairs {
		if len(pair.guest) > len(guest) {
			guest = pair.guest
		}
		if len(pair.monitor) > len(monitor) {
			monitor = string(pair.monitor)
		}
	}
	value := strings.Repeat("a", maxAnnotationValueLen)
	path := "/" + value[1:]
	// solo5DevNameRe accepts up to 67 characters.
	solo5Name := strings.Repeat("a", 67)
	annots := map[string]string{
		annotType:            guest,
		annotVersion:         value,
		annotBinary:          path,
		annotHypervisor:      monitor,
		annotInitrd:          path,
		annotSnapshot:        path,
		annotBlock:           path,
		annotBlockMntPoint:   path,
		annotMountRootfs:     "false",
		annotNetDev:          solo5Name,
		annotBlkDev:          solo5Name,
		annotHyperlightPorts: value,
		annotAdvertiseDNS:    "false",
	}
	confType := reflect.TypeFor[UnikernelConfig]()
	for i := range confType.NumField() {
		key, _, _ := strings.Cut(confType.Field(i).Tag.Get("json"), ",")
		if key != "-" {
			require.Contains(t, annots, key, "the test must set every field of urunc.json")
		}
	}

	bundle := writeBundleWithUruncJSON(t, annots)
	_, err := getConfigFromJSON(filepath.Join(bundle, rootfsDirName))
	assert.NoError(t, err)
}

// getConfigFromJSON refuses a device node at urunc.json before the open. The
// test uses the character device 1:5, /dev/zero. Only root can create a device
// node.
func TestGetUnikernelConfigRefusesDeviceNodeAsRoot(t *testing.T) {
	requireRoot(t)

	bundle := t.TempDir()
	rootfsDir := filepath.Join(bundle, rootfsDirName)
	require.NoError(t, os.Mkdir(rootfsDir, 0o755))
	require.NoError(t, unix.Mknod(filepath.Join(rootfsDir, uruncJSONFilename), unix.S_IFCHR|0o666, int(unix.Mkdev(1, 5)))) //#nosec G115 -- constant device number
	spec := &specs.Spec{Root: &specs.Root{Path: rootfsDirName}}

	_, err := getConfigFromJSON(rootfsDir)
	assert.ErrorIs(t, err, confinedfd.ErrNotRegular)
	_, err = GetUnikernelConfig(bundle, spec)
	assert.ErrorIs(t, err, confinedfd.ErrNotRegular)
	assert.NotErrorIs(t, err, ErrNotUnikernel)
}

// writeBundle creates a bundle directory with a config.json holding annots and
// an empty rootfs, as containerd provides one.
func writeBundle(t *testing.T, annots map[string]string) string {
	t.Helper()

	bundle := t.TempDir()
	assert.NoError(t, os.Mkdir(filepath.Join(bundle, rootfsDirName), 0o755))
	spec := specs.Spec{
		Version:     specs.Version,
		Linux:       &specs.Linux{},
		Root:        &specs.Root{Path: rootfsDirName},
		Annotations: annots,
	}

	data, err := json.Marshal(spec)
	assert.NoError(t, err)
	err = os.WriteFile(filepath.Join(bundle, configFilename), data, 0600)
	assert.NoError(t, err)

	return bundle
}

func TestNewAnnotationsSanity(t *testing.T) {
	// An invalid annotation value must not end up as ErrNotUnikernel.
	// Otherwise urunc would hand the container over to runc and the actual
	// reason of the failure would get lost.
	t.Run("invalid annotation does not fall back to runc", func(t *testing.T) {
		t.Parallel()
		annots := validAnnots()
		annots[annotMountRootfs] = "yes"

		_, err := New(writeBundle(t, annots), "test-container", t.TempDir(), defaultUruncConfig())
		assert.Error(t, err, "Expected New to fail for an invalid annotation value")
		assert.NotErrorIs(t, err, ErrNotUnikernel, "Expected a specific error instead of ErrNotUnikernel")
		assert.ErrorContains(t, err, annotMountRootfs, "Expected error to mention the annotation")
	})

	t.Run("valid annotations reach the container state", func(t *testing.T) {
		t.Parallel()
		annots := validAnnots()
		annots[annotMountRootfs] = "TRUE"

		u, err := New(writeBundle(t, annots), "test-container", t.TempDir(), defaultUruncConfig())
		assert.NoError(t, err, "Expected New to succeed")
		// The state also holds the urunc_config.* entries, so check only that
		// every annotation reached it unchanged.
		for key, val := range annots {
			assert.Equal(t, val, u.State.Annotations[key],
				"Expected %s to reach the container state unchanged", key)
		}
	})

	// vAccel is a host feature. Unless the urunc configuration enables it, a
	// container asking for it must not get created.
	t.Run("vAccel annotations are refused when vAccel is disabled", func(t *testing.T) {
		t.Parallel()
		annots := validAnnots()
		annots[annotVAccel] = "vsock"
		annots[annotRPCAddress] = "vsock://2:2049"

		_, err := New(writeBundle(t, annots), "test-container", t.TempDir(), defaultUruncConfig())
		assert.Error(t, err, "Expected New to fail when vAccel is disabled")
		assert.NotErrorIs(t, err, ErrNotUnikernel, "Expected a specific error instead of ErrNotUnikernel")
		assert.ErrorContains(t, err, annotVAccel, "Expected error to mention the annotation")
	})

	t.Run("vAccel annotations are accepted when vAccel is enabled", func(t *testing.T) {
		t.Parallel()
		annots := validAnnots()
		annots[annotVAccel] = "vsock"
		annots[annotRPCAddress] = "vsock://2:2049"
		cfg := defaultUruncConfig()
		cfg.Runtime.VAccel = true

		u, err := New(writeBundle(t, annots), "test-container", t.TempDir(), cfg)
		assert.NoError(t, err, "Expected New to succeed when vAccel is enabled")
		assert.Equal(t, "vsock://2:2049", u.State.Annotations[annotRPCAddress])
	})

	// A container without any urunc annotation is not a unikernel one and urunc
	// needs to hand it over to runc.
	t.Run("missing annotations fall back to runc", func(t *testing.T) {
		t.Parallel()
		_, err := New(writeBundle(t, map[string]string{}), "test-container", t.TempDir(), defaultUruncConfig())
		assert.ErrorIs(t, err, ErrNotUnikernel, "Expected ErrNotUnikernel for a plain container")
	})
}

// The unikernel binary is mandatory for every monitor that boots it, but
// hyperlight-unikraft embeds its own kernel, so an image may leave it out.
func TestValidateUnikernelBinaryRequirement(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name       string
		hypervisor string
		binary     string
		wantErr    bool
	}{
		{"qemu requires a binary", string(hypervisors.QemuVmm), "", true},
		{"firecracker requires a binary", string(hypervisors.FirecrackerVmm), "", true},
		{"qemu with a binary", string(hypervisors.QemuVmm), "/unikernel/app", false},
		{"hyperlight-unikraft boots its embedded kernel without one", string(hypervisors.HyperlightVmm), "", false},
		{"hyperlight-unikraft boots a kernel from the image instead", string(hypervisors.HyperlightVmm), "/unikernel/kernel", false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			conf := &UnikernelConfig{
				UnikernelType:   unikernels.UnikraftUnikernel,
				Hypervisor:      tc.hypervisor,
				UnikernelBinary: tc.binary,
			}
			err := conf.validate()
			if tc.wantErr {
				assert.Error(t, err)
				assert.ErrorContains(t, err, annotBinary)
				return
			}
			assert.NoError(t, err)
		})
	}
}

// An image whose annotations name a type and a monitor but no binary is not a
// unikernel container for the monitors that need a binary, and goes to runc as
// before. A urunc.json without a binary fails the create instead, since an
// image that ships urunc.json asks for a unikernel container.
func TestNewWithoutBinary(t *testing.T) {
	t.Parallel()

	t.Run("qemu without a binary still falls back to runc", func(t *testing.T) {
		t.Parallel()
		annots := validAnnots()
		delete(annots, annotBinary)

		_, err := New(writeBundle(t, annots), "test-container", t.TempDir(), defaultUruncConfig())
		assert.ErrorIs(t, err, ErrNotUnikernel, "Expected ErrNotUnikernel without a binary on qemu")
	})

	t.Run("hyperlight-unikraft without a binary is a unikernel container", func(t *testing.T) {
		t.Parallel()
		annots := validAnnots()
		delete(annots, annotBinary)
		annots[annotHypervisor] = string(hypervisors.HyperlightVmm)
		annots[annotInitrd] = "/unikernel/initrd.cpio"

		u, err := New(writeBundle(t, annots), "test-container", t.TempDir(), defaultUruncConfig())
		assert.NoError(t, err, "Expected New to succeed without a binary on hyperlight-unikraft")
		assert.Equal(t, "", u.State.Annotations[annotBinary])
	})

	// urunc.json stores its values base64-encoded, so the monitor is only
	// recognizable once decoded. A missing binary fails the create there,
	// and hyperlight-unikraft still needs none.
	t.Run("qemu without a binary in urunc.json fails", func(t *testing.T) {
		t.Parallel()
		annots := validAnnots()
		delete(annots, annotBinary)

		_, err := New(writeBundleWithUruncJSON(t, annots), "test-container", t.TempDir(), defaultUruncConfig())
		assert.ErrorContains(t, err, annotBinary)
		assert.NotErrorIs(t, err, ErrNotUnikernel, "Expected a specific error instead of ErrNotUnikernel")
	})

	t.Run("a value of urunc.json that is not base64 fails", func(t *testing.T) {
		t.Parallel()
		bundle := writeBundle(t, map[string]string{})
		data := []byte(`{"` + annotType + `":"not base64!"}`)
		require.NoError(t, os.WriteFile(filepath.Join(bundle, rootfsDirName, uruncJSONFilename), data, 0o600))

		_, err := New(bundle, "test-container", t.TempDir(), defaultUruncConfig())
		assert.ErrorContains(t, err, "failed to decode")
		assert.NotErrorIs(t, err, ErrNotUnikernel, "Expected a specific error instead of ErrNotUnikernel")
	})

	t.Run("hyperlight-unikraft without a binary in urunc.json is a unikernel container", func(t *testing.T) {
		t.Parallel()
		annots := validAnnots()
		delete(annots, annotBinary)
		annots[annotHypervisor] = string(hypervisors.HyperlightVmm)
		annots[annotInitrd] = "/unikernel/initrd.cpio"

		u, err := New(writeBundleWithUruncJSON(t, annots), "test-container", t.TempDir(), defaultUruncConfig())
		assert.NoError(t, err, "Expected New to succeed without a binary on hyperlight-unikraft")
		assert.Equal(t, string(hypervisors.HyperlightVmm), u.State.Annotations[annotHypervisor])
		assert.Equal(t, "", u.State.Annotations[annotBinary])
	})
}

// writeBundleWithUruncJSON writes a bundle whose spec carries no urunc
// annotations and whose rootfs holds them in urunc.json, base64-encoded as
// the packaging tools write it.
func writeBundleWithUruncJSON(t *testing.T, annots map[string]string) string {
	t.Helper()

	bundle := writeBundle(t, map[string]string{})
	encoded := make(map[string]string, len(annots))
	for k, v := range annots {
		encoded[k] = base64.StdEncoding.EncodeToString([]byte(v))
	}
	data, err := json.Marshal(encoded)
	assert.NoError(t, err)
	rootfs := filepath.Join(bundle, rootfsDirName)
	assert.NoError(t, os.MkdirAll(rootfs, 0o755))
	assert.NoError(t, os.WriteFile(filepath.Join(rootfs, uruncJSONFilename), data, 0o600))

	return bundle
}

// A snapshot is a saved hluk guest, so it replaces the binary and the initrd
// and only hyperlight-unikraft can resume it.
func TestValidateValuesSnapshot(t *testing.T) {
	t.Parallel()

	hyperlight := string(hypervisors.HyperlightVmm)
	testCases := []struct {
		name    string
		annots  map[string]string
		wantErr bool
	}{
		{
			name: "snapshot alone on hyperlight-unikraft",
			annots: map[string]string{
				annotType:       unikernels.UnikraftUnikernel,
				annotHypervisor: hyperlight,
				annotSnapshot:   "/unikernel/snapshot",
			},
		},
		{
			name: "snapshot with an initrd is rejected",
			annots: map[string]string{
				annotType:       unikernels.UnikraftUnikernel,
				annotHypervisor: hyperlight,
				annotSnapshot:   "/unikernel/snapshot",
				annotInitrd:     "/unikernel/initrd.cpio",
			},
			wantErr: true,
		},
		{
			name: "snapshot with a binary is rejected",
			annots: map[string]string{
				annotType:       unikernels.UnikraftUnikernel,
				annotHypervisor: hyperlight,
				annotSnapshot:   "/unikernel/snapshot",
				annotBinary:     "/unikernel/kernel",
			},
			wantErr: true,
		},
		{
			name: "snapshot on qemu is rejected",
			annots: map[string]string{
				annotType:       unikernels.UnikraftUnikernel,
				annotHypervisor: string(hypervisors.QemuVmm),
				annotBinary:     "/unikernel/app",
				annotSnapshot:   "/unikernel/snapshot",
			},
			wantErr: true,
		},
		{
			name: "snapshot on firecracker is rejected",
			annots: map[string]string{
				annotType:       unikernels.UnikraftUnikernel,
				annotHypervisor: string(hypervisors.FirecrackerVmm),
				annotBinary:     "/unikernel/app",
				annotSnapshot:   "/unikernel/snapshot",
			},
			wantErr: true,
		},
		{
			name: "snapshot path escaping the image is rejected",
			annots: map[string]string{
				annotType:       unikernels.UnikraftUnikernel,
				annotHypervisor: hyperlight,
				annotSnapshot:   "../snapshot",
			},
			wantErr: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := validateAnnots(tc.annots)
			if tc.wantErr {
				assert.Error(t, err)
				assert.ErrorContains(t, err, annotSnapshot, "Expected error to mention the annotation")
				return
			}
			assert.NoError(t, err)
		})
	}
}

// The ports annotation lists the ports a hyperlight-unikraft guest may serve
// on, and no other monitor can enforce it.
func TestValidateValuesHyperlightPorts(t *testing.T) {
	t.Parallel()

	hyperlight := map[string]string{
		annotType:       unikernels.UnikraftUnikernel,
		annotHypervisor: string(hypervisors.HyperlightVmm),
		annotInitrd:     "/unikernel/initrd.cpio",
	}
	qemu := map[string]string{
		annotType:       unikernels.UnikraftUnikernel,
		annotHypervisor: string(hypervisors.QemuVmm),
		annotBinary:     "/unikernel/app",
	}
	testCases := []struct {
		name    string
		base    map[string]string
		ports   string
		wantErr bool
	}{
		{name: "a port", base: hyperlight, ports: "8080"},
		{name: "ports and ranges", base: hyperlight, ports: "80,443,8000-8100"},
		{name: "the whole range", base: hyperlight, ports: "1-65535"},
		{name: "unset on qemu", base: qemu, ports: ""},
		{name: "port zero is rejected", base: hyperlight, ports: "0", wantErr: true},
		{name: "a port above 65535 is rejected", base: hyperlight, ports: "65536", wantErr: true},
		{name: "a range from high to low is rejected", base: hyperlight, ports: "8100-8000", wantErr: true},
		{name: "a trailing comma is rejected", base: hyperlight, ports: "80,", wantErr: true},
		{name: "all is not a value", base: hyperlight, ports: "all", wantErr: true},
		{name: "none is not a value", base: hyperlight, ports: "none", wantErr: true},
		{name: "a word is rejected", base: hyperlight, ports: "http", wantErr: true},
		{name: "a value on qemu is rejected", base: qemu, ports: "8080", wantErr: true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			annots := maps.Clone(tc.base)
			if tc.ports != "" {
				annots[annotHyperlightPorts] = tc.ports
			}
			err := validateAnnots(annots)
			if tc.wantErr {
				assert.ErrorContains(t, err, annotHyperlightPorts, "Expected error to mention the annotation")
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestIsNullDevice(t *testing.T) {
	t.Parallel()

	null, err := os.Open(os.DevNull)
	assert.NoError(t, err)
	defer null.Close()
	assert.True(t, isNullDevice(null), "Expected /dev/null to be detected")

	reader, writer, err := os.Pipe()
	assert.NoError(t, err)
	defer reader.Close()
	defer writer.Close()
	assert.False(t, isNullDevice(reader), "Expected a pipe not to be /dev/null")

	file, err := os.Create(filepath.Join(t.TempDir(), "stdin"))
	assert.NoError(t, err)
	defer file.Close()
	assert.False(t, isNullDevice(file), "Expected a file not to be /dev/null")
}
