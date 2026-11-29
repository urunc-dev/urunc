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
	"runtime"
	"strconv"
	"strings"

	securejoin "github.com/cyphar/filepath-securejoin"
	"github.com/urunc-dev/urunc/internal/constants"
	"github.com/urunc-dev/urunc/pkg/unikontainers/initrd"
	"github.com/urunc-dev/urunc/pkg/unikontainers/types"
)

const (
	LinuxUnikernel   string = "linux"
	urunitConfPath   string = "/urunit.conf"
	retainInitrdPath string = "/sys/firmware/initrd"
	// containerBootInit is the init of a generic container boot: /init in the
	// boot initrd. It is the init mode of the urunit binary, which mounts the
	// shared container rootfs, switches to it and becomes the supervisor of
	// the container's command. The exec agent runs inside that supervisor.
	containerBootInit string = "/init"
	defaultHostname   string = "urunc"
	maxHostnameLen    int    = 64
	envStartMarker    string = "UES"
	envEndMarker      string = "UEE"
	lpcStartMarker    string = "UCS" // Linux process config start marker
	lpcEndMarker      string = "UCE" // Linux process config end marker
	blkStartMarker    string = "UBS" // Block-based mounts start marker
	blkEndMarker      string = "UBE" // Block-based mounts end marker
	padMarker         string = "PAD" // Ends the configuration; padding follows
)

type Linux struct {
	App        string
	Command    string
	Monitor    string
	Hostname   string
	Env        []string
	Net        LinuxNet
	Blk        []types.BlockDevParams
	RootFsType string
	// RootFsFsType is the filesystem of a block rootfs (e.g. ext2). A generic
	// container boot uses it to spell rootfstype= on the kernel command line so
	// the boot initrd's /init can mount /dev/vda.
	RootFsFsType string
	// Verbose mirrors urunc's log verbosity: when false the guest kernel boots
	// quietly (see CommandString).
	Verbose    bool
	InitrdConf bool
	ProcConfig types.ProcessConfig
	// args is the application command, verbatim, for urunit's configuration.
	args []string
	// ContainerBoot marks a generic container boot (see types.UnikernelParams).
	// The guest then boots BootInitrd, the host boot initrd mounted into the
	// monitor rootfs, through a private copy carrying the urunit configuration.
	ContainerBoot bool
	BootInitrd    string
	// InitrdFiles go into that private copy too, next to /urunit.conf.
	InitrdFiles []types.InitrdFile
	// hostOS overrides the package's hostOS, for tests.
	hostOS string
}

type LinuxNet struct {
	Address string
	Gateway string
	Mask    string
	// DNS is the nameserver ip= names, read back from /proc/net/pnp in the
	// guest. Empty names none.
	DNS string
	// DHCP asks the kernel to configure eth0 over DHCP, in place of a static
	// address.
	DHCP bool
}

// hostOS is the OS a command line is built for when a Linux names none.
// The package tests pin it to linux.
var hostOS = runtime.GOOS

// containerBootVzInit is the init hull's macOS container boots start for a
// virtiofs root. It mounts the virtiofs tag rootfs itself, so the command line
// names no root for it.
const containerBootVzInit = "/vz-init"

// vzInitBoot reports whether a container boot starts containerBootVzInit:
// hull on macOS, with the image root shared over virtiofs. A block root, and
// every Linux host, boots containerBootInit with the root on the command line.
func (l *Linux) vzInitBoot() bool {
	host := l.hostOS
	if host == "" {
		host = hostOS
	}
	return l.ContainerBoot && host == "darwin" && l.RootFsType == "virtiofs"
}

func IsIPInSubnet(ln LinuxNet) bool {
	ip := net.ParseIP(ln.Address)
	gw := net.ParseIP(ln.Gateway)
	mask := net.IPMask(net.ParseIP(ln.Mask).To4())
	subnet := gw.Mask(mask)

	return ip.Mask(mask).Equal(subnet)
}

// panicParam is how the guest's kernel handles a panic. A panicked guest
// resets at once, which ends the VM on every monitor but Vz:
// Virtualization.framework reboots it, so a guest whose init died would boot
// again and again. On Vz the panic just stops the guest.
func (l *Linux) panicParam() string {
	if l.Monitor == "vz" {
		return "panic=0"
	}
	return "panic=-1"
}

// kernelHostname returns the host name for the kernel's ip= argument: the
// container's, or urunc when it is unset or cannot be passed there. ':' and
// blanks would split the argument, and the kernel holds at most 64 bytes.
func kernelHostname(name string) string {
	if name == "" || len(name) > maxHostnameLen || strings.ContainsAny(name, ": \t\n") {
		return defaultHostname
	}
	return name
}

// ipParam is the kernel's ip= for eth0: DHCP, a static address with the
// host name and the nameserver when one is named, or nothing.
func (n LinuxNet) ipParam(hostname string) string {
	switch {
	case n.DHCP:
		return "ip=dhcp"
	case n.Address != "":
		ip := fmt.Sprintf("ip=%s::%s:%s:%s:eth0:off", n.Address, n.Gateway, n.Mask, kernelHostname(hostname))
		if n.DNS != "" {
			ip += ":" + n.DNS
		}
		return ip
	}
	return ""
}

// initEntry is the init the kernel starts: the application, or for a
// container boot the boot initrd's /init, which is /vz-init for hull's
// virtiofs root on macOS.
func (l *Linux) initEntry() string {
	if !l.ContainerBoot || (l.App != "" && l.App != containerBootInit) {
		return l.App
	}
	if l.vzInitBoot() {
		return containerBootVzInit
	}
	return containerBootInit
}

func (l *Linux) CommandString() (string, error) {
	rdinit := ""
	bootParams := l.panicParam()

	// TODO: Check if this check causes any performance drop
	// or explore alternative implementations
	// Mirror urunc's log verbosity onto the guest kernel console. When urunc is
	// not in a debug level, boot quietly (quiet lowers the console log level so
	// only warnings and worse are printed); a debug level leaves the kernel's
	// default verbose console output in place.
	if !l.Verbose {
		bootParams += " quiet"
	}

	consoleStr := ""
	// TODO: Check under which conditions console should be set to
	// ttyS0 or ttyAMA0. Currently, we have noticed that FC requires ttyS0
	// for both amd64 and arm64.
	switch {
	case l.Monitor == "qemu" || l.Monitor == "vz":
		// QEMU and Vz provide a virtio console (hvc0). Prefer it over the
		// emulated UART, where every output byte costs a VM exit. With
		// no UART in use, also skip the 8250 driver probing at boot.
		// Requires CONFIG_VIRTIO_CONSOLE=y in the guest kernel.
		consoleStr = "console=hvc0 8250.nr_uarts=0"
	case l.Monitor == "cloud-hypervisor" && runtime.GOARCH == "arm64":
		// Cloud Hypervisor's arm64 UART is a PL011, ttyAMA0, with no ttyS0.
		// Enabling it also appends earlycon= to the command line, after the
		// "--" that starts the app's arguments. The virtio console has
		// neither problem.
		consoleStr = "console=hvc0"
	case l.Monitor == "hvi" && runtime.GOARCH == "arm64":
		// hvi has no virtio console. Its arm64 UART is a PL011.
		consoleStr = "console=ttyAMA0"
	default:
		consoleStr = "console=ttyS0"
	}
	bootParams += " " + consoleStr

	switch l.RootFsType {
	case "block":
		rootParams := "root=/dev/vda rw"
		// A generic container boot hands mounting to the boot initrd's /init,
		// which needs the filesystem to mount /dev/vda. A urunit guest mounts the
		// rootfs itself and does not need it on the command line.
		if l.ContainerBoot && l.RootFsFsType != "" {
			rootParams += " rootfstype=" + l.RootFsFsType
		}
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
		if !l.vzInitBoot() {
			rootParams := "root=fs0 rw rootfstype=virtiofs"
			bootParams += " " + rootParams
		}
	case "overlay-block":
		// The initrd's /urunc-rootfs-lower and /urunc-rootfs-upper name the
		// root, and /init refuses a root= next to them.
	}
	if ip := l.Net.ipParam(l.Hostname); ip != "" {
		bootParams += " " + ip
	}
	switch {
	case !l.InitrdConf:
		for _, eVar := range l.Env {
			bootParams += " " + eVar
		}
	case l.ContainerBoot:
		// The environment travels in the urunit configuration appended to the
		// boot initrd. Its /init copies that file into the new root and points
		// urunit at it with URUNIT_CONFIG, so nothing is needed here. The root
		// parameters above stay: /init mounts the rootfs they describe itself,
		// since with an initramfs the kernel leaves that to early userspace.
		rdinit = "rd"
	case l.RootFsType == "initrd":
		bootParams += " URUNIT_CONFIG="
		bootParams += urunitConfPath
	default:
		bootParams += " retain_initrd URUNIT_CONFIG="
		bootParams += retainInitrdPath
	}
	if !IsIPInSubnet(l.Net) {
		bootParams += " URUNIT_DEFROUTE=1"
	}
	// Cloud Hypervisor restarts the VM on a guest reset instead of exiting (it
	// has no -no-reboot), which would loop a block boot forever and fail a
	// shared-fs one on the gone virtiofsd. Tell urunit to power the guest off
	// instead, which Cloud Hypervisor turns into a clean exit. qemu (-no-reboot)
	// and firecracker already exit on a reset, so they keep urunit's default.
	// Vz reboots the VM on a reset the same way.
	if l.ContainerBoot && (l.Monitor == "cloud-hypervisor" || l.Monitor == "vz") {
		bootParams += " URUNIT_POWEROFF=1"
	}
	if app := l.initEntry(); app != "" {
		initParams := rdinit + "init=" + app
		// The kernel command line cannot carry an arbitrary argument list: it
		// drops quotes and empty arguments, a "--" in the command cuts it off,
		// and it is truncated at 2048 bytes. urunit reads the command from its
		// configuration instead, one record per argument.
		if len(l.ProcConfig.Args) == 0 {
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
			drive := fmt.Sprintf("format=raw,if=none,id=%s,file=%s", aBlock.ID, aBlock.Source)
			if aBlock.ReadOnly {
				drive += ",readonly=on"
			}
			blkArgs = append(blkArgs, types.MonitorBlockArgs{
				ExactArgs: []string{
					"-device", fmt.Sprintf("virtio-blk-pci,serial=%s,drive=%s", aBlock.ID, aBlock.ID),
					"-drive", drive,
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
	case "cloud-hypervisor", "hvi":
		// urunit finds a block volume by the serial its ID names, as on
		// qemu. The rootfs disk is /dev/vda and needs none.
		for _, aBlock := range l.Blk {
			serial := aBlock.ID
			if serial == "rootfs" {
				serial = ""
			}
			blkArgs = append(blkArgs, types.MonitorBlockArgs{
				ID:       aBlock.ID,
				Path:     aBlock.Source,
				Serial:   serial,
				ReadOnly: aBlock.ReadOnly,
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
		if l.urunitConfAsInitrd() {
			extraCliArgs.ExtraInitrd = urunitConfPath
		}
		return extraCliArgs
	case "firecracker", "cloud-hypervisor", "hvi":
		if l.urunitConfAsInitrd() {
			return types.MonitorCliArgs{
				ExtraInitrd: urunitConfPath,
			}
		}
		return types.MonitorCliArgs{}
	default:
		return types.MonitorCliArgs{}
	}
}

// urunitConfAsInitrd reports whether the urunit configuration is handed to the
// guest as the initrd itself (read back through /sys/firmware/initrd). That is
// the case for a urunit guest with a non-initrd rootfs, except for a generic
// container boot, which has a real boot initrd and appends the configuration
// to it.
func (l *Linux) urunitConfAsInitrd() bool {
	return l.InitrdConf && l.RootFsType != "initrd" && !l.ContainerBoot
}

func (l *Linux) Init(data types.UnikernelParams) error {
	l.ContainerBoot = data.ContainerBoot
	l.BootInitrd = data.InitrdPath
	l.InitrdFiles = data.InitrdFiles

	var err error
	if l.ContainerBoot {
		err = l.parseContainerBootCmdLine(data.CmdLine)
	} else {
		err = l.parseCmdLine(data.CmdLine)
	}
	if err != nil {
		return err
	}

	l.configureNetwork(data.Net)
	l.Blk = data.Block
	l.RootFsType = data.Rootfs.Type
	l.RootFsFsType = data.Rootfs.FsType
	l.Verbose = data.Verbose
	l.Env = data.EnvVars
	l.Monitor = data.Monitor
	l.Hostname = data.Hostname
	l.ProcConfig = data.ProcConf

	// if the application contains urunit, then we assume
	// that the init process is based on our urunit
	// and hence it can handle the information we pass to
	// it through initrd. A generic container boot always hands over to the
	// urunit shipped in its boot initrd.
	l.InitrdConf = l.ContainerBoot || strings.Contains(l.App, "urunit")
	if l.InitrdConf {
		l.ProcConfig.Args = l.args
		err := l.setupUrunitConfig(data.Rootfs)
		if err != nil {
			return err
		}
	}

	return nil
}

// parseCmdLine extracts the application and command from command line arguments.
// Multi-word arguments are wrapped in single quotes for urunit compatibility.
func (l *Linux) parseCmdLine(cmdLine []string) error {
	if len(cmdLine) == 0 {
		return fmt.Errorf("no init was specified")
	}

	normalizedArgs := normalizeArgs(cmdLine)
	l.App = normalizedArgs[0]
	l.args = cmdLine[1:]
	if len(normalizedArgs) > 1 {
		l.Command = strings.Join(normalizedArgs[1:], " ")
	} else {
		l.Command = ""
	}

	return nil
}

// parseContainerBootCmdLine sets up the command line of a generic container
// boot: the boot initrd's /init is the guest init and the whole container
// command (entrypoint and arguments) is passed to it, to be handed over to
// urunit after the switch_root.
func (l *Linux) parseContainerBootCmdLine(cmdLine []string) error {
	if len(cmdLine) == 0 {
		return fmt.Errorf("no command was specified for the container")
	}

	l.App = containerBootInit
	l.args = cmdLine
	l.Command = strings.Join(normalizeArgs(cmdLine), " ")

	return nil
}

// normalizeArgs trims the arguments and wraps multi-word ones in single quotes
// for urunit compatibility.
func normalizeArgs(cmdLine []string) []string {
	normalizedArgs := make([]string, len(cmdLine))
	for i, arg := range cmdLine {
		arg = strings.TrimSpace(arg)
		if strings.Contains(arg, " ") {
			normalizedArgs[i] = "'" + arg + "'"
		} else {
			normalizedArgs[i] = arg
		}
	}

	return normalizedArgs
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
	switch {
	case l.ContainerBoot:
		err = l.setupContainerBootInitrd(urunitConfig)
	case l.RootFsType == "initrd":
		var initrdToUpdate string
		initrdToUpdate, err = securejoin.SecureJoin(constants.ContainerRootfsMountPath, rfs.Path)
		if err != nil {
			return fmt.Errorf("failed to setup urunit config: %w", err)
		}
		err = initrd.AddFileToInitrd(initrdToUpdate, urunitConfig, urunitConfPath)
	default:
		err = createFile(urunitConfPath, urunitConfig)
	}

	if err != nil {
		return fmt.Errorf("failed to setup urunit config: %w", err)
	}

	return nil
}

// setupContainerBootInitrd writes the initrd a generic container boot guest
// actually boots: a private copy of the host boot initrd, which is mounted
// read-only into the monitor rootfs and shared by every container booting
// from it, with only the urunit configuration of this container appended as
// /urunit.conf. The initrd's /init copies that file into the new root and
// points urunit at it. Everything else the guest needs (the command line, the
// environment and the network files) reaches it through the kernel command
// line, this configuration and the bind mounts of the shared rootfs.
func (l *Linux) setupContainerBootInitrd(urunitConfig string) error {
	if l.BootInitrd == "" {
		return fmt.Errorf("container boot requires the path of the boot initrd")
	}

	err := copyFile(l.BootInitrd, constants.ContainerBootGuestInitrdPath)
	if err != nil {
		return fmt.Errorf("could not copy the boot initrd: %w", err)
	}

	err = initrd.AddFileToInitrd(constants.ContainerBootGuestInitrdPath, urunitConfig, urunitConfPath)
	if err != nil {
		return err
	}
	for _, f := range l.InitrdFiles {
		if !initrdFileNameOK(f.Name) {
			return fmt.Errorf("refusing to add %q to the initrd", f.Name)
		}
		err = initrd.AddFileToInitrd(constants.ContainerBootGuestInitrdPath, f.Data, f.Name)
		if err != nil {
			return err
		}
	}
	return nil
}

// initrdFileNameOK reports whether name may be added to the guest initrd. The
// guest init reads only /urunc-* files at the top of the initrd, so nothing
// else, and in particular no /init, may be written there.
func initrdFileNameOK(name string) bool {
	rest, ok := strings.CutPrefix(name, "/urunc-")
	return ok && rest != "" && !strings.ContainsAny(rest, "/\x00")
}

// buildUrunitConfig creates the configuration content for urunit from the
// guest's environment, process identity and block mounts.
func (l *Linux) buildUrunitConfig() string {
	return BuildUrunitConfig(l.Env, l.ProcConfig, l.Blk, l.Monitor)
}

// BuildUrunitConfig renders a urunit configuration from the container's
// environment, process identity and auxiliary block mounts, in urunit's
// NUL-terminated record format (the UES/UEE environment, UCS/UCE process
// config and UBS/UBE block mounts). monitor is the monitor family:
// firecracker names its block devices with an FC prefix.
//
// It is exported so that runners outside this package, which stage the guest
// rootfs and write this file themselves, produce the exact config urunit
// expects instead of duplicating the format.
func BuildUrunitConfig(env []string, proc types.ProcessConfig, blk []types.BlockDevParams, monitor string) string {
	c := newUrunitConfig()
	c.envs(env)
	c.record(lpcStartMarker)
	c.record("UID:", strconv.FormatUint(uint64(proc.UID), 10))
	c.record("GID:", strconv.FormatUint(uint64(proc.GID), 10))
	c.record("WD:", proc.WorkDir)
	if len(proc.Args) > 0 {
		c.record("ARC:", strconv.Itoa(len(proc.Args)))
		for _, a := range proc.Args {
			c.record("ARV:", a)
		}
	}
	c.record(lpcEndMarker)
	c.blocks(blk, monitor)
	return c.String()
}

// urunitConfig builds a urunit configuration. Every record, section markers
// included, ends with a NUL character, which can not appear in an environment
// variable or an argument. Hence, values are written verbatim, even if they
// contain new lines. This is the format of urunc-dev/urunc#1111 and
// nubificus/urunit#17, so both urunit readers take it.
type urunitConfig struct {
	sb strings.Builder
}

func newUrunitConfig() *urunitConfig {
	return &urunitConfig{}
}

// record writes the concatenation of parts as a single record.
func (c *urunitConfig) record(parts ...string) {
	for _, p := range parts {
		c.sb.WriteString(p)
	}
	c.sb.WriteByte(0)
}

// envs writes the environment variable list.
func (c *urunitConfig) envs(env []string) {
	c.record(envStartMarker)
	for _, e := range env {
		c.record(e)
	}
	c.record(envEndMarker)
}

// blocks writes the block-based mounts, except the rootfs.
func (c *urunitConfig) blocks(blk []types.BlockDevParams, monitor string) {
	c.record(blkStartMarker)
	for _, b := range blk {
		// The rootfs disk, and the disks of an overlay-block root, are
		// mounted by the guest init, not by urunit.
		if b.ID == "rootfs" || b.MountPoint == "" {
			continue
		}
		id := b.ID
		if monitor == "firecracker" {
			id = "FC" + id
		}
		c.record("ID:", id)
		c.record("MP:", b.MountPoint)
	}
	c.record(blkEndMarker)
}

// padTo ends the configuration with a PAD record and pads it with new lines
// to a multiple of size bytes. urunit ignores everything after PAD.
func (c *urunitConfig) padTo(size int) {
	c.record(padMarker)
	for c.sb.Len()%size != 0 {
		c.sb.WriteByte('\n')
	}
}

func (c *urunitConfig) String() string {
	return c.sb.String()
}

func newLinux() *Linux {
	linuxStruct := new(Linux)
	return linuxStruct
}
