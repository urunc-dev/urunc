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

//revive:disable:var-naming
package types

import "golang.org/x/sys/unix"

// ResolvConfPath is where the resolv.conf of the container is mounted in the
// monitor rootfs, for a monitor that installs it in the guest.
const ResolvConfPath = "/etc/resolv.conf"

type Unikernel interface {
	Init(UnikernelParams) error
	CommandString() (string, error)
	SupportsBlock() bool
	SupportsFS(string) bool
	MonitorNetCli(string, string) []string
	MonitorBlockCli() []MonitorBlockArgs
	MonitorSharedfsCli(string, string) []string
	MonitorCli() MonitorCliArgs
	MaxVCPUs() uint
}

type VMM interface {
	// BuildExecCmd builds and validates the VMM command arguments without executing.
	// This is used to verify the command can be built before reporting container as started.
	// The returned slice contains the command path as the first element followed by arguments.
	BuildExecCmd(args ExecArgs, ukernel Unikernel) ([]string, error)
	// PreExec performs any monitor-specific setup that must happen after BuildExecCmd
	// succeeds but before syscall.Exec is called. Most monitors can return nil
	// (no-op).
	PreExec(args ExecArgs) error
	Stop(int) error
	Signal(int, unix.Signal) error
	Path() string
	UsesKVM() bool
	// UsesTUNTAP reports whether the guest gets its network through a tap
	// device, which urunc creates in the container's network namespace and
	// redirects the traffic of the container's interface to. A monitor that
	// opens the guest's sockets itself, in that namespace, reports false, and
	// urunc leaves the interface untouched: redirecting its traffic to a tap
	// would take it away from those sockets.
	UsesTUNTAP() bool
	SupportsSharedfs(string) bool
	SupportsControlSocket() bool
	MaxVCPUs() uint
}

// NetDevParams describes the network of the container: its interface, and
// the tap device that the traffic of the interface is redirected to when the
// monitor uses one. A container started with no network leaves it empty.
type NetDevParams struct {
	IP        string // The veth device IP
	Mask      string // The veth device mask
	Gateway   string // The veth device gateway
	MAC       string // The MAC address of the guest network device
	TapDev    string // The tap device name
	MTU       int    // The MTU value of the tap device
	DNSServer string // The nameserver of the container, empty if there is none
}

type BlockDevParams struct {
	Source         string
	MountPoint     string
	FsType         string
	ID             string
	HostMountPoint string
	LoopAutoclear  bool
	MountOptions   string
	// IsExplicit marks a Source that is a path inside the container's image
	// rootfs (an explicit block image)
	IsExplicit bool
}

type SharedfsParams struct {
	Type string // The type of shared-fs 9p or virtiofs
	Path string // The path in the host to share with guest
}

type RootfsParams struct {
	Type        string // The type of rootfs (block, initrd, 9pfs, virtiofs)
	Path        string // The path in the host where rootfs resides
	MountedPath string // The mountpoint in the host where the rootfs is mounted
	MonRootfs   string // The rootfs for the monitor process
}

// Specific to Linux
type ProcessConfig struct {
	UID     uint32 // The uid of the process inside the guest
	GID     uint32 // The gid of the process inside the guest
	WorkDir string // The workdir of the process inside the guest
}

// UnikernelParams holds the data required by the unikernels commandline
type UnikernelParams struct {
	CmdLine    []string // The cmdline provided by the image
	EnvVars    []string // The environment variables provided by the image
	Monitor    string   // The monitor where guest will execute
	Version    string   // The version of the unikernel
	Hostname   string   // The container's host name from the OCI spec
	InitrdPath string   // The path to the initrd of the unikernel
	NetDevName string   // The name of the guest network device declared at build time
	BlkDevName string   // The name of the guest block device declared at build time
	Net        NetDevParams
	Block      []BlockDevParams
	Rootfs     RootfsParams  // Information about rootfs
	ProcConf   ProcessConfig // Information for the process execution inside the guest
}

// ExecArgs holds the data required by Execve to start the VMM
// FIXME: add extra fields if required by additional VMM's
type ExecArgs struct {
	ContainerID   string   // The container ID
	Environment   []string // The environment variables of the monitor
	Command       string   // The unikernel's command line
	Seccomp       bool     // Enable or disable seccomp filters for the VMM
	MemSizeB      uint64   // The size of the memory provided to the VM in bytes
	ResolvConf    bool     // The container's resolv.conf is mounted at ResolvConfPath in the monitor rootfs, for a monitor that installs it in the guest
	Ports         string   // The ports the guest may serve on, as the annotation of the monitor lists them; "" for any
	VCPUs         uint     // The number of vCPUs to allocate
	UnikernelPath string   // The path of the unikernel inside rootfs
	InitrdPath    string   // The path to the initrd of the unikernel
	SnapshotPath  string   // The directory of a saved hluk snapshot inside the image; empty boots the kernel and initrd
	VAccelType    string   // Specifies the vAccel acceleration type(e.g. vsock). When empty, vAccel is disabled
	VSockDevPath  string   // The directory inside the monitor rootfs with the vAccel unix sockets
	VSockDevID    int      // The guest-cid
	SocketPath    string   // The path of the monitor's control socket (empty means no control socket)
	Net           NetDevParams
	Sharedfs      SharedfsParams
}

type MonitorCliArgs struct {
	ExtraInitrd string
	OtherArgs   []string
}

type MonitorBlockArgs struct {
	ID        string
	Path      string
	ExactArgs []string
}

// ExtraBinConfig struct is used to hold specific configuration for extra binaries
// like virtiofsd. It is parsed from the urunc config file or state.json annotations
type ExtraBinConfig struct {
	Path     string   `toml:"path"`                         // The path to the binary
	Options  string   `toml:"options,omitempty"`            // Optional cli options for the extra binary
	HostLibs []string `toml:"host_libs,omitempty" json:"-"` // Optional host library paths the binary needs (only used by create)
}

// MonitorConfig struct is used to hold hypervisor specific configuration
// that is parsed from the urunc config file or state.json annotations
type MonitorConfig struct {
	DefaultMemoryMB uint `toml:"default_memory_mb"`
	// vCPU count of the sandbox when the policy does not derive one from the
	// container (only used by create)
	DefaultVCPUs uint `toml:"default_vcpus" json:"-"`
	// Optional path to the hypervisor binary
	BinaryPath string `toml:"path,omitempty"`
	// Optional host paths of the data files (e.g. Qemu's BIOS), or of a
	// single directory with them (only used by create)
	DataFiles []string `toml:"data_files,omitempty" json:"-"`
	// Optional: enable vhost for network performance optimization
	Vhost bool `toml:"vhost,omitempty"`
	// Optional path for the monitor's control socket (unset means no
	// control socket)
	SocketPath string `toml:"socket_path,omitempty"`
	// Optional host library paths the monitor needs (only used by create)
	HostLibs []string `toml:"host_libs,omitempty" json:"-"`
	// Optional cap on the vCPU count of the sandbox, 0 for no cap (only
	// used by create)
	MaxVCPUs uint `toml:"max_vcpus,omitempty" json:"-"`
	// Optional policy that sizes the vCPUs of the sandbox: fixed,
	// cgroups_down or cgroups_up (only used by create)
	VCPUSizingPolicy string `toml:"vcpu_sizing_policy,omitempty" json:"-"`
}
