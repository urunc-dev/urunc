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
	"net"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/urunc-dev/urunc/internal/constants"
	"github.com/urunc-dev/urunc/pkg/unikontainers/initrd"
	"github.com/urunc-dev/urunc/pkg/unikontainers/types"
)

const (
	LinuxUnikernel   string = "linux"
	urunitPath       string = "/urunit"
	urunitConfPath   string = "/urunit.conf"
	retainInitrdPath string = "/sys/firmware/initrd"
	defaultHostname  string = "urunc"
	envStartMarker   string = "UES"
	envEndMarker     string = "UEE"
	lpcStartMarker   string = "UCS" // Linux process config start marker
	lpcEndMarker     string = "UCE" // Linux process config end marker
	blkStartMarker   string = "UBS" // Block-based mounts start marker
	blkEndMarker     string = "UBE" // Block-based mounts end marker
)

type Linux struct {
	App        string
	Command    string
	Args       []string // application command, verbatim, for urunit
	Monitor    string
	Hostname   string
	Env        []string
	Net        LinuxNet
	Blk        []types.BlockDevParams
	RootFsType string
	InitrdConf bool
	ProcConfig types.ProcessConfig
}

type LinuxNet struct {
	Address string
	Gateway string
	Mask    string
}

func IsIPInSubnet(ln LinuxNet) bool {
	ip := net.ParseIP(ln.Address)
	gw := net.ParseIP(ln.Gateway)
	mask := net.IPMask(net.ParseIP(ln.Mask).To4())
	subnet := gw.Mask(mask)

	return ip.Mask(mask).Equal(subnet)
}

// hostnameRe matches a host name the kernel's ip= can carry: one label of at
// most 64 bytes, the size of the kernel's node name. A '.' ends the host name
// in ip=, a ':' ends the field, and the kernel splits its command line on
// blanks, '\v', '\f', '\r' and 0xA0.
var hostnameRe = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)

// ValidHostname reports whether name can be the host name in the kernel's ip=.
func ValidHostname(name string) bool {
	return hostnameRe.MatchString(name)
}

// kernelHostname returns the host name for the kernel's ip= argument: the
// container's, or urunc when it is unset or invalid.
func kernelHostname(name string) string {
	if !ValidHostname(name) {
		return defaultHostname
	}
	return name
}

func (l *Linux) CommandString() (string, error) {
	rdinit := ""
	bootParams := "panic=-1"

	// TODO: Check if this check causes any performance drop
	// or explore alternative implementations
	consoleStr := ""
	// TODO: Check under which conditions console should be set to
	// ttyS0 or ttyAMA0. Currently, we have noticed that FC requires ttyS0
	// and Qemu ttyAMA0 for aarch64 while for amd64 both are fine with ttyS0
	if runtime.GOARCH == "arm64" && l.Monitor == "qemu" {
		consoleStr = "console=ttyAMA0"
	} else {
		consoleStr = "console=ttyS0"
	}
	bootParams += " " + consoleStr

	switch l.RootFsType {
	case "block":
		rootParams := "root=/dev/vda rw"
		bootParams += " " + rootParams
	case "initrd":
		rootParams := "root=/dev/ram0 rw"
		rdinit = "rd"
		bootParams += " " + rootParams
	case "9pfs":
		rootParams := "root=fs0 rw rootfstype=9p rootflags="
		rootParams += "trans=virtio,version=9p2000.L,msize=5000000,cache=mmap,posixacl"
		bootParams += " " + rootParams
	case "virtiofs":
		rootParams := "root=fs0 rw rootfstype=virtiofs"
		bootParams += " " + rootParams
	}
	if l.Net.Address != "" {
		netParams := fmt.Sprintf("ip=%s::%s:%s:%s:eth0:off",
			l.Net.Address,
			l.Net.Gateway,
			l.Net.Mask,
			kernelHostname(l.Hostname))
		bootParams += " " + netParams
	}
	if !l.InitrdConf {
		for _, eVar := range l.Env {
			bootParams += " " + eVar
		}
	} else {
		if l.RootFsType == "initrd" {
			bootParams += " URUNIT_CONFIG="
			bootParams += urunitConfPath
		} else {
			bootParams += " retain_initrd URUNIT_CONFIG="
			bootParams += retainInitrdPath
		}
	}
	if !IsIPInSubnet(l.Net) {
		bootParams += " URUNIT_DEFROUTE=1"
	}
	if l.App != "" {
		initParams := rdinit + "init=" + l.App
		// urunit takes the application command from its configuration
		if !l.InitrdConf {
			initParams += " -- " + l.Command
		}
		bootParams += " " + initParams
	}

	return bootParams, nil
}

func (l *Linux) SupportsBlock() bool {
	return true
}

func (l *Linux) SupportsFS(fsType string) bool {
	switch fsType {
	case "ext2":
		return true
	case "ext3":
		return true
	case "ext4":
		return true
	case "9pfs":
		return true
	case "virtiofs":
		return true
	default:
		return false
	}
}

func (l *Linux) MonitorNetCli(_ string, _ string) []string {
	return nil
}

func (l *Linux) MonitorBlockCli() []types.MonitorBlockArgs {
	if len(l.Blk) == 0 {
		return nil
	}
	blkArgs := make([]types.MonitorBlockArgs, 0, len(l.Blk))
	switch l.Monitor {
	case "qemu":
		for _, aBlock := range l.Blk {
			blkArgs = append(blkArgs, types.MonitorBlockArgs{
				ExactArgs: []string{
					"-device", fmt.Sprintf("virtio-blk-pci,serial=%s,drive=%s", aBlock.ID, aBlock.ID),
					"-drive", fmt.Sprintf("format=raw,if=none,id=%s,file=%s", aBlock.ID, aBlock.Source),
				},
			})
		}
	case "firecracker":
		for _, aBlock := range l.Blk {
			id := aBlock.ID
			if l.Monitor == "firecracker" {
				id = "FC" + aBlock.ID
			}
			blkArgs = append(blkArgs, types.MonitorBlockArgs{
				ID:   id,
				Path: aBlock.Source,
			})
		}
	case "cloud-hypervisor":
		for _, aBlock := range l.Blk {
			blkArgs = append(blkArgs, types.MonitorBlockArgs{
				ID:   aBlock.ID,
				Path: aBlock.Source,
			})
		}
	default:
		return nil
	}

	return blkArgs
}

// MonitorSharedfsCli exposes the 9p shared rootfs over QEMU's PCI transport.
func (l *Linux) MonitorSharedfsCli(fsType string, path string) []string {
	if l.Monitor != "qemu" || fsType != "9pfs" {
		return nil
	}
	return []string{
		"-fsdev", "local,id=rootfs9p,security_model=none,multidevs=remap,path=" + path,
		"-device", "virtio-9p-pci,fsdev=rootfs9p,mount_tag=fs0",
	}
}

func (l *Linux) MonitorCli() types.MonitorCliArgs {
	switch l.Monitor {
	case "qemu":
		extraCliArgs := types.MonitorCliArgs{
			OtherArgs: []string{"-no-reboot", "-nodefaults"},
		}
		if l.InitrdConf && l.RootFsType != "initrd" {
			extraCliArgs.ExtraInitrd = urunitConfPath
		}
		return extraCliArgs
	case "firecracker", "cloud-hypervisor":
		if l.InitrdConf && l.RootFsType != "initrd" {
			return types.MonitorCliArgs{
				ExtraInitrd: urunitConfPath,
			}
		}
		return types.MonitorCliArgs{}
	default:
		return types.MonitorCliArgs{}
	}
}

func (l *Linux) Init(data types.UnikernelParams) error {
	err := l.parseCmdLine(cmdLineWithUrunit(data.CmdLine))
	if err != nil {
		return err
	}

	l.configureNetwork(data.Net)
	l.Blk = data.Block
	l.RootFsType = data.Rootfs.Type
	l.Env = data.EnvVars
	l.Monitor = data.Monitor
	l.Hostname = data.Hostname
	l.ProcConfig = data.ProcConf

	// if the application contains urunit, then we assume
	// that the init process is based on our urunit
	// and hence it can handle the information we pass to
	// it through initrd.
	l.InitrdConf = strings.Contains(l.App, "urunit")
	if l.InitrdConf {
		err := l.setupUrunitConfig(data.Rootfs)
		if err != nil {
			return err
		}
	}

	return nil
}

// cmdLineWithUrunit makes urunit the init of a command that Argo Workflows
// wraps in argoexec, since the kernel command line cannot carry argoexec's
// arguments. If the wrapped command, after the first "--", already starts
// urunit, that urunit moves to the front, so that only one urunit runs.
func cmdLineWithUrunit(cmdLine []string) []string {
	if len(cmdLine) == 0 || filepath.Base(cmdLine[0]) != "argoexec" {
		return cmdLine
	}

	initPath := urunitPath
	sep := slices.Index(cmdLine, "--")
	if sep >= 0 && sep+1 < len(cmdLine) && strings.Contains(cmdLine[sep+1], "urunit") {
		initPath = cmdLine[sep+1]
		cmdLine = slices.Concat(cmdLine[:sep+1], cmdLine[sep+2:])
	}

	return append([]string{initPath}, cmdLine...)
}

// parseCmdLine extracts the application and command from command line arguments.
func (l *Linux) parseCmdLine(cmdLine []string) error {
	if len(cmdLine) == 0 {
		return fmt.Errorf("no init was specified")
	}

	l.App = cmdLine[0]
	l.Args = cmdLine[1:]
	l.Command = strings.Join(cmdLine[1:], " ")

	return nil
}

// configureNetwork sets up network parameters.
func (l *Linux) configureNetwork(net types.NetDevParams) {
	l.Net.Address = net.IP
	l.Net.Gateway = net.Gateway
	l.Net.Mask = net.Mask
}

// setupUrunitConfig creates the urunit configuration file with environment variables.
func (l *Linux) setupUrunitConfig(rfs types.RootfsParams) error {
	urunitConfig := l.buildUrunitConfig()

	var err error
	if l.RootFsType == "initrd" {
		err = initrd.AddFileToInitrd(constants.ContainerRootfsMountPath, rfs.Path, urunitConfig, urunitConfPath)
	} else {
		err = createFile(urunitConfPath, urunitConfig)
	}

	if err != nil {
		return fmt.Errorf("failed to setup urunit config: %w", err)
	}

	return nil
}

// buildEnvConfig creates the environment configuration content for urunit.
func (l *Linux) buildUrunitConfig() string {
	// Format: UES\n<env1>\n<env2>\n...\nUEE\n
	var sb strings.Builder
	sb.WriteString(envStartMarker)
	sb.WriteString("\n")
	if len(l.Env) > 0 {
		sb.WriteString(strings.Join(l.Env, "\n"))
		sb.WriteString("\n")
	}
	sb.WriteString(envEndMarker)
	sb.WriteString("\n")
	sb.WriteString(lpcStartMarker)
	sb.WriteString("\n")
	sb.WriteString("UID:")
	sb.WriteString(strconv.FormatUint(uint64(l.ProcConfig.UID), 10))
	sb.WriteString("\n")
	sb.WriteString("GID:")
	sb.WriteString(strconv.FormatUint(uint64(l.ProcConfig.GID), 10))
	sb.WriteString("\n")
	sb.WriteString("WD:")
	sb.WriteString(l.ProcConfig.WorkDir)
	sb.WriteString("\n")
	if l.ProcConfig.NoStdin {
		sb.WriteString("TRM:0\n")
	}
	sb.WriteString("ARC:")
	sb.WriteString(strconv.Itoa(len(l.Args)))
	sb.WriteString("\n")
	for _, arg := range l.Args {
		sb.WriteString("ARV:")
		sb.WriteString(arg)
		sb.WriteString("\n")
	}
	sb.WriteString(lpcEndMarker)
	sb.WriteString("\n")
	sb.WriteString(blkStartMarker)
	sb.WriteString("\n")
	for _, b := range l.Blk {
		if b.ID == "rootfs" {
			continue
		}
		sb.WriteString("ID:")
		if l.Monitor == "firecracker" {
			sb.WriteString("FC")
		}
		sb.WriteString(b.ID)
		sb.WriteString("\n")
		sb.WriteString("MP:")
		sb.WriteString(b.MountPoint)
		sb.WriteString("\n")
	}
	sb.WriteString(blkEndMarker)
	sb.WriteString("\n")
	return sb.String()
}

func newLinux() *Linux {
	linuxStruct := new(Linux)
	return linuxStruct
}
