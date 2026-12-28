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
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/opencontainers/runtime-spec/specs-go"
	"github.com/sirupsen/logrus"
	"github.com/urunc-dev/urunc/pkg/unikontainers/hypervisors"
	"github.com/urunc-dev/urunc/pkg/unikontainers/internal/confinedfd"
	"github.com/urunc-dev/urunc/pkg/unikontainers/unikernels"
)

// Important: Unfortunately Golang does not allow to use constant values for
// struct tags. As a result, please always keep the constant definitions and the
// UnikernelConfig struct below in sync.

// Urunc specific annotations
// Always keep it in sync with the struct UnikernelConfig struct
const (
	annotUruncPrefix     = "com.urunc.unikernel."
	annotType            = "com.urunc.unikernel.unikernelType"
	annotVersion         = "com.urunc.unikernel.unikernelVersion"
	annotBinary          = "com.urunc.unikernel.binary"
	annotHypervisor      = "com.urunc.unikernel.hypervisor"
	annotInitrd          = "com.urunc.unikernel.initrd"
	annotSnapshot        = "com.urunc.unikernel.snapshot"
	annotBlock           = "com.urunc.unikernel.block"
	annotBlockMntPoint   = "com.urunc.unikernel.blkMntPoint"
	annotMountRootfs     = "com.urunc.unikernel.mountRootfs"
	annotNetDev          = "com.urunc.unikernel.solo5NetDev"
	annotBlkDev          = "com.urunc.unikernel.solo5BlkDev"
	annotVAccel          = "com.urunc.unikernel.vAccel"
	annotRPCAddress      = "com.urunc.unikernel.RPCAddress"
	annotHyperlightPorts = "com.urunc.unikernel.hyperlightPorts"
	annotAdvertiseDNS    = "com.urunc.unikernel.advertiseDNS"
)

// Annotations that other runtimes set and urunc only reads.
const (
	annotCRICntrName  = "io.kubernetes.cri.container-name"
	criQueueProxyCntr = "queue-proxy"
	criUserCntr       = "user-container"
)

// maxUruncJSONSize bounds urunc.json, since the image controls its size.
// validateValues bounds every value, so the largest valid urunc.json stays
// below 40 KiB. TestGetConfigFromJSONLargestValidFile checks that bound.
const maxUruncJSONSize = 64 << 10

// allowedPathRe constrains the characters of the filepaths that we receive
// through the annotations, since these paths end up in the command line of the
// monitor. Instead of listing every rune that is unsafe, we accept only the ones
// that a filepath inside an image is expected to have.
var allowedPathRe = regexp.MustCompile(`^[A-Za-z0-9._/-]+$`)

type guestMonitorPair struct {
	monitor hypervisors.VmmType
	guest   string
}

var supportedGuestMonitorPairs = map[guestMonitorPair]bool{
	{hypervisors.HvtVmm, unikernels.RumprunUnikernel}:           true,
	{hypervisors.HvtVmm, unikernels.MirageUnikernel}:            true,
	{hypervisors.SptVmm, unikernels.RumprunUnikernel}:           true,
	{hypervisors.SptVmm, unikernels.MirageUnikernel}:            true,
	{hypervisors.QemuVmm, unikernels.MewzUnikernel}:             true,
	{hypervisors.QemuVmm, unikernels.MirageUnikernel}:           true,
	{hypervisors.QemuVmm, unikernels.UnikraftUnikernel}:         true,
	{hypervisors.QemuVmm, unikernels.LinuxUnikernel}:            true,
	{hypervisors.QemuVmm, unikernels.HermitUnikernel}:           true,
	{hypervisors.QemuVmm, unikernels.FreeBSDUnikernel}:          true,
	{hypervisors.FirecrackerVmm, unikernels.LinuxUnikernel}:     true,
	{hypervisors.FirecrackerVmm, unikernels.UnikraftUnikernel}:  true,
	{hypervisors.FirecrackerVmm, unikernels.FreeBSDUnikernel}:   true,
	{hypervisors.CloudHypervisorVmm, unikernels.LinuxUnikernel}: true,
	{hypervisors.HyperlightVmm, unikernels.UnikraftUnikernel}:   true,
	{hypervisors.HviVmm, unikernels.LinuxUnikernel}:             true,
}

// A UnikernelConfig struct holds the info provided by bima image on how to execute our unikernel
type UnikernelConfig struct {
	UnikernelType    string `json:"com.urunc.unikernel.unikernelType"`
	UnikernelVersion string `json:"com.urunc.unikernel.unikernelVersion"`
	UnikernelBinary  string `json:"com.urunc.unikernel.binary"`
	Hypervisor       string `json:"com.urunc.unikernel.hypervisor"`
	Initrd           string `json:"com.urunc.unikernel.initrd,omitempty"`
	Snapshot         string `json:"com.urunc.unikernel.snapshot,omitempty"`
	Block            string `json:"com.urunc.unikernel.block,omitempty"`
	BlkMntPoint      string `json:"com.urunc.unikernel.blkMntPoint,omitempty"`
	MountRootfs      string `json:"com.urunc.unikernel.mountRootfs"`
	NetDev           string `json:"com.urunc.unikernel.solo5NetDev,omitempty"`
	BlkDev           string `json:"com.urunc.unikernel.solo5BlkDev,omitempty"`
	HyperlightPorts  string `json:"com.urunc.unikernel.hyperlightPorts,omitempty"`
	AdvertiseDNS     string `json:"com.urunc.unikernel.advertiseDNS,omitempty"`
	// The vAccel annotations are deliberately not part of urunc.json, since their
	// values are runtime specific and therefore we should only reach them
	// through the annotations of the spec.
	VAccel     string `json:"-"`
	RPCAddress string `json:"-"`
}

// solo5DevNameRe constrains the valid values of a network or block device
// identifier for Solo5 guests when received from the annotations.
var solo5DevNameRe = regexp.MustCompile(`^[A-Za-z0-9]{1,67}$`)

// hyperlightPortsRe constrains the ports a hyperlight-unikraft guest may serve
// on to a comma-separated list of ports and LOW-HIGH ranges.
var hyperlightPortsRe = regexp.MustCompile(`^[0-9]{1,5}(-[0-9]{1,5})?(,[0-9]{1,5}(-[0-9]{1,5})?)*$`)

var ErrNotUnikernel = errors.New("this is not a urunc container")

// validate checks if the mandatory configuration fields are present. It
// expects decoded values: the annotations of the spec as the shim hands them
// over, or a urunc.json that decode() has been through.
func (c *UnikernelConfig) validate() error {
	if c.UnikernelType == "" {
		return fmt.Errorf("unikernel configuration is missing mandatory field: %s", annotType)
	}
	if c.Hypervisor == "" {
		return fmt.Errorf("unikernel configuration is missing mandatory field: %s", annotHypervisor)
	}
	// The unikernel binary is what a monitor boots, so an image cannot do
	// without one. hyperlight-unikraft is the exception: hluk embeds a
	// kernel and takes the binary only as the kernel to boot instead.
	if c.UnikernelBinary == "" && hypervisors.VmmType(c.Hypervisor) != hypervisors.HyperlightVmm {
		return fmt.Errorf("unikernel configuration is missing mandatory field: %s", annotBinary)
	}
	return nil
}

// GetUnikernelConfig tries to get the Unikernel config from the bundle annotations.
// If that fails, it gets the Unikernel config from the urunc.json file inside the rootfs.
// Only a missing urunc.json returns ErrNotUnikernel, which hands the container
// to runc. Every other failure is an error that fails the create.
func GetUnikernelConfig(bundleDir string, spec *specs.Spec) (*UnikernelConfig, error) {
	conf := getConfigFromSpec(spec)
	err := conf.validate()
	if err == nil {
		// TODO: in case of urunc executed without shim, the annotations would remain encoded
		return conf, nil
	}

	// Failed to fetch urunc annotations from spec, fallback to urunc.json
	uniklog.Info("failed to fetch urunc annotations from spec, fallback to urunc.json")
	rootFSDir := spec.Root.Path
	if !filepath.IsAbs(rootFSDir) {
		rootFSDir = filepath.Join(bundleDir, rootFSDir)
	}
	jsonConf, err := getConfigFromJSON(rootFSDir)
	if errors.Is(err, ErrNotUnikernel) {
		return nil, ErrNotUnikernel
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", uruncJSONFilename, err)
	}

	// urunc.json exists, so the image asks for a urunc container, and a
	// bad value fails the create instead of handing the container to runc.
	// urunc.json holds its values base64-encoded, and validate() looks at
	// the hypervisor's value, so decode first.
	err = jsonConf.decode()
	if err != nil {
		return nil, fmt.Errorf("failed to decode %s: %w", uruncJSONFilename, err)
	}

	err = jsonConf.validate()
	if err != nil {
		return nil, fmt.Errorf("invalid %s: %w", uruncJSONFilename, err)
	}

	// The vAccel annotations are runtime specific and deliberately never
	// stored in urunc.json. In any case, if they have been set at runtime
	// then they must be read from the spec annotations, so that images
	// configured through urunc.json can still use vAccel
	jsonConf.VAccel = spec.Annotations[annotVAccel]
	jsonConf.RPCAddress = spec.Annotations[annotRPCAddress]
	// The ports a hyperlight-unikraft guest may serve on are a choice of the
	// deployment first, and of the image second: an annotation of the spec
	// replaces whatever urunc.json says, and validateValues() checks it as it
	// does for an image configured through the spec.
	if ports := spec.Annotations[annotHyperlightPorts]; ports != "" {
		jsonConf.HyperlightPorts = ports
	}

	return jsonConf, nil
}

// getConfigFromSpec retrieves the urunc specific annotations from the spec and populates the Unikernel config.
func getConfigFromSpec(spec *specs.Spec) *UnikernelConfig {
	unikernelType := spec.Annotations[annotType]
	unikernelVersion := spec.Annotations[annotVersion]
	unikernelBinary := spec.Annotations[annotBinary]
	hypervisor := spec.Annotations[annotHypervisor]
	initrd := spec.Annotations[annotInitrd]
	snapshot := spec.Annotations[annotSnapshot]
	block := spec.Annotations[annotBlock]
	blkMntPoint := spec.Annotations[annotBlockMntPoint]
	MountRootfs := spec.Annotations[annotMountRootfs]
	netDev := spec.Annotations[annotNetDev]
	blkDev := spec.Annotations[annotBlkDev]
	hyperlightPorts := spec.Annotations[annotHyperlightPorts]
	advertiseDNS := spec.Annotations[annotAdvertiseDNS]
	vAccel := spec.Annotations[annotVAccel]
	rpcAddress := spec.Annotations[annotRPCAddress]
	uniklog.WithFields(logrus.Fields{
		"unikernelType":    unikernelType,
		"unikernelVersion": unikernelVersion,
		"unikernelBinary":  unikernelBinary,
		"hypervisor":       hypervisor,
		"initrd":           initrd,
		"snapshot":         snapshot,
		"block":            block,
		"blkMntPoint":      blkMntPoint,
		"mountRootfs":      MountRootfs,
		"netDev":           netDev,
		"blkDev":           blkDev,
		"hyperlightPorts":  hyperlightPorts,
		"advertiseDNS":     advertiseDNS,
		"vAccel":           vAccel,
		"rpcAddress":       rpcAddress,
	}).WithField("source", "spec").Debug("urunc annotations")

	return &UnikernelConfig{
		UnikernelBinary:  unikernelBinary,
		UnikernelVersion: unikernelVersion,
		UnikernelType:    unikernelType,
		Hypervisor:       hypervisor,
		Initrd:           initrd,
		Snapshot:         snapshot,
		Block:            block,
		BlkMntPoint:      blkMntPoint,
		MountRootfs:      MountRootfs,
		NetDev:           netDev,
		BlkDev:           blkDev,
		HyperlightPorts:  hyperlightPorts,
		AdvertiseDNS:     advertiseDNS,
		VAccel:           vAccel,
		RPCAddress:       rpcAddress,
	}
}

// getConfigFromJSON retrieves the Unikernel config parameters from the
// urunc.json file inside the rootfs.
//
// Arguments:
//   - rootfs: the container rootfs. urunc.json lies in its root directory.
//
// Returns:
//   - the config, with the values still base64-encoded.
//   - an error that wraps ErrNotUnikernel when urunc.json does not exist. The
//     container then goes to runc.
//   - another error when urunc.json is not a regular file, is larger than
//     maxUruncJSONSize or is not valid JSON, or when the rootfs or urunc.json
//     can not be opened or read. The create then fails.
func getConfigFromJSON(rootfs string) (*UnikernelConfig, error) {
	root, err := confinedfd.OpenRoot(rootfs)
	if err != nil {
		return nil, err
	}
	defer root.Close()

	// Only a missing urunc.json marks a container for runc. An image that
	// ships a urunc.json asks for a unikernel container, so every problem
	// with the file fails the create.
	file, err := confinedfd.OpenAt(root, uruncJSONFilename, os.O_RDONLY)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%w: %w", ErrNotUnikernel, err)
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()

	// One byte past the limit tells a file at the limit from a larger one.
	byteData, err := io.ReadAll(io.LimitReader(file, maxUruncJSONSize+1))
	if err != nil {
		return nil, err
	}
	if len(byteData) > maxUruncJSONSize {
		return nil, fmt.Errorf("%s is larger than %d bytes", uruncJSONFilename, maxUruncJSONSize)
	}

	var conf UnikernelConfig
	err = json.Unmarshal(byteData, &conf)
	if err != nil {
		return nil, err
	}
	uniklog.WithFields(logrus.Fields{
		"unikernelType":    tryDecode(conf.UnikernelType),
		"unikernelVersion": tryDecode(conf.UnikernelVersion),
		"unikernelBinary":  tryDecode(conf.UnikernelBinary),
		"hypervisor":       tryDecode(conf.Hypervisor),
		"initrd":           tryDecode(conf.Initrd),
		"snapshot":         tryDecode(conf.Snapshot),
		"block":            tryDecode(conf.Block),
		"blkMntPoint":      tryDecode(conf.BlkMntPoint),
		"mountRootfs":      tryDecode(conf.MountRootfs),
		"netDev":           tryDecode(conf.NetDev),
		"blkDev":           tryDecode(conf.BlkDev),
		"hyperlightPorts":  tryDecode(conf.HyperlightPorts),
		"advertiseDNS":     tryDecode(conf.AdvertiseDNS),
	}).WithField("source", uruncJSONFilename).Debug("urunc annotations")

	return &conf, nil
}

func tryDecode(s string) string {
	decoded, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		uniklog.WithError(err).Errorf("Failed to decode string: %s", s)
		return s
	}
	return string(decoded)
}

// decode decodes the base64 encoded values of the Unikernel config
func (c *UnikernelConfig) decode() error {
	decoded, err := base64.StdEncoding.DecodeString(c.Hypervisor)
	if err != nil {
		return fmt.Errorf("failed to decode Hypervisor: %v", err)
	}
	c.Hypervisor = string(decoded)

	decoded, err = base64.StdEncoding.DecodeString(c.UnikernelType)
	if err != nil {
		return fmt.Errorf("failed to decode UnikernelType: %v", err)
	}
	c.UnikernelType = string(decoded)

	decoded, err = base64.StdEncoding.DecodeString(c.UnikernelVersion)
	if err != nil {
		return fmt.Errorf("failed to decode UnikernelVersion: %v", err)
	}
	c.UnikernelVersion = string(decoded)

	decoded, err = base64.StdEncoding.DecodeString(c.UnikernelBinary)
	if err != nil {
		return fmt.Errorf("failed to decode UnikernelBinary: %v", err)
	}
	c.UnikernelBinary = string(decoded)

	decoded, err = base64.StdEncoding.DecodeString(c.Initrd)
	if err != nil {
		return fmt.Errorf("failed to decode Initrd: %v", err)
	}
	c.Initrd = string(decoded)

	decoded, err = base64.StdEncoding.DecodeString(c.Snapshot)
	if err != nil {
		return fmt.Errorf("failed to decode Snapshot: %v", err)
	}
	c.Snapshot = string(decoded)

	decoded, err = base64.StdEncoding.DecodeString(c.Block)
	if err != nil {
		return fmt.Errorf("failed to decode Block: %v", err)
	}
	c.Block = string(decoded)

	decoded, err = base64.StdEncoding.DecodeString(c.BlkMntPoint)
	if err != nil {
		return fmt.Errorf("failed to decode BlockMntPoint: %v", err)
	}
	c.BlkMntPoint = string(decoded)

	decoded, err = base64.StdEncoding.DecodeString(c.MountRootfs)
	if err != nil {
		return fmt.Errorf("failed to decode mountRootfs: %v", err)
	}
	c.MountRootfs = string(decoded)

	decoded, err = base64.StdEncoding.DecodeString(c.NetDev)
	if err != nil {
		return fmt.Errorf("failed to decode netDev: %v", err)
	}
	c.NetDev = string(decoded)
	decoded, err = base64.StdEncoding.DecodeString(c.BlkDev)
	if err != nil {
		return fmt.Errorf("failed to decode blkDev: %v", err)
	}
	c.BlkDev = string(decoded)

	decoded, err = base64.StdEncoding.DecodeString(c.HyperlightPorts)
	if err != nil {
		return fmt.Errorf("failed to decode hyperlightPorts: %v", err)
	}
	c.HyperlightPorts = string(decoded)
	decoded, err = base64.StdEncoding.DecodeString(c.AdvertiseDNS)
	if err != nil {
		return fmt.Errorf("failed to decode advertiseDNS: %v", err)
	}
	c.AdvertiseDNS = string(decoded)

	return nil
}

// Map returns a map containing the Unikernel config data
func (c *UnikernelConfig) Map() map[string]string {
	myMap := make(map[string]string)
	if c.UnikernelType != "" {
		myMap[annotType] = c.UnikernelType
	}
	if c.UnikernelVersion != "" {
		myMap[annotVersion] = c.UnikernelVersion
	}
	if c.Hypervisor != "" {
		myMap[annotHypervisor] = c.Hypervisor
	}
	if c.UnikernelBinary != "" {
		myMap[annotBinary] = c.UnikernelBinary
	}
	if c.Initrd != "" {
		myMap[annotInitrd] = c.Initrd
	}
	if c.Snapshot != "" {
		myMap[annotSnapshot] = c.Snapshot
	}
	if c.Block != "" {
		myMap[annotBlock] = c.Block
	}
	if c.BlkMntPoint != "" {
		myMap[annotBlockMntPoint] = c.BlkMntPoint
	}
	if c.MountRootfs != "" {
		myMap[annotMountRootfs] = c.MountRootfs
	}
	if c.NetDev != "" {
		myMap[annotNetDev] = c.NetDev
	}
	if c.BlkDev != "" {
		myMap[annotBlkDev] = c.BlkDev
	}
	if c.HyperlightPorts != "" {
		myMap[annotHyperlightPorts] = c.HyperlightPorts
	}
	if c.AdvertiseDNS != "" {
		myMap[annotAdvertiseDNS] = c.AdvertiseDNS
	}
	if c.VAccel != "" {
		myMap[annotVAccel] = c.VAccel
	}
	if c.RPCAddress != "" {
		myMap[annotRPCAddress] = c.RPCAddress
	}

	return myMap
}

// maxAnnotationValueLen bounds the length of the unbounded annotation values.
// Choosing 4096 since it limits paths and version values.
const maxAnnotationValueLen = 4096

// validateValues checks that the value of every urunc annotation has the
// expected format. It complements validate(), which only checks that the
// mandatory annotations are present.
func (c *UnikernelConfig) validateValues() error {
	monitor := hypervisors.VmmType(c.Hypervisor)
	if !supportedGuestMonitorPairs[guestMonitorPair{monitor, c.UnikernelType}] {
		return fmt.Errorf("unsupported guest monitor pair %s %s", c.Hypervisor, c.UnikernelType)
	}
	// A snapshot is a saved hluk guest, kernel and rootfs included, so it
	// stands in for both the binary and the initrd, and hluk refuses either
	// alongside it. No other monitor can resume one.
	if c.Snapshot != "" {
		if monitor != hypervisors.HyperlightVmm {
			return fmt.Errorf("%s is only supported by %s", annotSnapshot, hypervisors.HyperlightVmm)
		}
		if c.UnikernelBinary != "" || c.Initrd != "" {
			return fmt.Errorf("%s cannot be combined with %s or %s", annotSnapshot, annotBinary, annotInitrd)
		}
	}

	if len(c.UnikernelVersion) > maxAnnotationValueLen {
		return fmt.Errorf("%s value is longer than %d bytes", annotVersion, maxAnnotationValueLen)
	}

	err := validateAnnotationPathClean(annotBinary, c.UnikernelBinary, true)
	if err != nil {
		return err
	}

	err = validateAnnotationPathClean(annotInitrd, c.Initrd, true)
	if err != nil {
		return err
	}

	err = validateAnnotationPathClean(annotSnapshot, c.Snapshot, true)
	if err != nil {
		return err
	}

	err = validateAnnotationPathClean(annotBlock, c.Block, true)
	if err != nil {
		return err
	}

	err = validateAnnotationPathClean(annotBlockMntPoint, c.BlkMntPoint, false)
	if err != nil {
		return err
	}

	if c.MountRootfs != "" {
		_, err = strconv.ParseBool(c.MountRootfs)
		if err != nil {
			return fmt.Errorf("invalid value %q for %s: expected a boolean: %w", c.MountRootfs, annotMountRootfs, err)
		}
	}

	if c.AdvertiseDNS != "" {
		_, err = strconv.ParseBool(c.AdvertiseDNS)
		if err != nil {
			return fmt.Errorf("invalid value %q for %s: expected a boolean: %w", c.AdvertiseDNS, annotAdvertiseDNS, err)
		}
	}

	err = validateSolo5DevName(annotNetDev, c.NetDev)
	if err != nil {
		return err
	}

	err = validateSolo5DevName(annotBlkDev, c.BlkDev)
	if err != nil {
		return err
	}

	err = validateHyperlightPorts(monitor, c.HyperlightPorts)
	if err != nil {
		return err
	}

	if c.VAccel == "" {
		if c.RPCAddress != "" {
			return fmt.Errorf("%s is set, but %s is not", annotRPCAddress, annotVAccel)
		}

		return nil
	}

	if c.VAccel != "vsock" {
		return fmt.Errorf("invalid value %q for %s: expected \"vsock\"", c.VAccel, annotVAccel)
	}

	if c.RPCAddress == "" {
		return fmt.Errorf("vAccel is set but %s is missing", annotRPCAddress)
	}

	if len(c.RPCAddress) > maxAnnotationValueLen {
		return fmt.Errorf("%s value is longer than %d bytes", annotRPCAddress, maxAnnotationValueLen)
	}

	regex, exists := vAccelAddressRe[c.Hypervisor]
	if !exists {
		return fmt.Errorf("%s does not support vAccel", c.Hypervisor)
	}

	if !regex.MatchString(c.RPCAddress) {
		return fmt.Errorf("invalid value %q for %s: it does not match the expected format for %s", c.RPCAddress, annotRPCAddress, c.Hypervisor)
	}

	return nil
}

// validateSolo5DevName verifies that val is a valid Solo5 network or block
// device identifier. An empty value is accepted, since the device is optional.
func validateSolo5DevName(key string, val string) error {
	if val == "" {
		return nil
	}

	if !solo5DevNameRe.MatchString(val) {
		return fmt.Errorf("%s must match %s, got %q", key, solo5DevNameRe.String(), val)
	}

	return nil
}

// validateHyperlightPorts verifies that val lists the ports a
// hyperlight-unikraft guest may serve on: ports and LOW-HIGH ranges within
// 1-65535, separated by commas.
// An empty value is accepted, since the guest then serves on any port, as a
// container does. No other monitor can limit the ports of a guest.
func validateHyperlightPorts(monitor hypervisors.VmmType, val string) error {
	if val == "" {
		return nil
	}

	if monitor != hypervisors.HyperlightVmm {
		return fmt.Errorf("%s is only supported by %s", annotHyperlightPorts, hypervisors.HyperlightVmm)
	}

	if len(val) > maxAnnotationValueLen {
		return fmt.Errorf("%s value is longer than %d bytes", annotHyperlightPorts, maxAnnotationValueLen)
	}

	if !hyperlightPortsRe.MatchString(val) {
		return fmt.Errorf("%s must match %s, got %q", annotHyperlightPorts, hyperlightPortsRe.String(), val)
	}

	for _, item := range strings.Split(val, ",") {
		lowStr, highStr, isRange := strings.Cut(item, "-")
		if !isRange {
			highStr = lowStr
		}
		// The regexp already limited both to digits.
		low, _ := strconv.Atoi(lowStr)
		high, _ := strconv.Atoi(highStr)
		if low < 1 || high > 65535 || low > high {
			return fmt.Errorf("%s must list ports within 1-65535 and ranges from low to high, got %q", annotHyperlightPorts, item)
		}
	}

	return nil
}

// validateAnnotationPathClean verifies that val looks like a filepath with
// simple plain characters and is also clean.
func validateAnnotationPathClean(key string, val string, rejectRoot bool) error {
	if val == "" {
		return nil
	}

	if len(val) > maxAnnotationValueLen {
		return fmt.Errorf("%s value is longer than %d bytes", key, maxAnnotationValueLen)
	}

	if !allowedPathRe.MatchString(val) {
		return fmt.Errorf("%s must match %s, got %q", key, allowedPathRe.String(), val)
	}

	if strings.HasPrefix(val, "..") {
		return fmt.Errorf("%s must not start with '..', got %q", key, val)
	}

	if strings.HasPrefix(val, "-") {
		return fmt.Errorf("%s must not start with '-', got %q", key, val)
	}

	cleaned := filepath.Clean(val)
	if cleaned != val {
		return fmt.Errorf("%s must be a clean path, got %q", key, val)
	}

	if cleaned == "." {
		return fmt.Errorf("%s must not be '.', got %q", key, val)
	}

	if cleaned == "/" && rejectRoot {
		return fmt.Errorf("%s must not be '/', got %q", key, val)
	}

	return nil
}
