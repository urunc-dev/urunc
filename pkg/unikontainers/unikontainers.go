//go:build linux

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
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/urunc-dev/urunc/internal/constants"
	"github.com/urunc-dev/urunc/pkg/network"
	"github.com/urunc-dev/urunc/pkg/unikontainers/hypervisors"
	"github.com/urunc-dev/urunc/pkg/unikontainers/types"
	"github.com/urunc-dev/urunc/pkg/unikontainers/unikernels"
	"github.com/vishvananda/netlink/nl"
	"golang.org/x/sys/unix"

	securejoin "github.com/cyphar/filepath-securejoin"
	pathrs "github.com/cyphar/filepath-securejoin/pathrs-lite"
	"github.com/opencontainers/runtime-spec/specs-go"
	"github.com/sirupsen/logrus"
	m "github.com/urunc-dev/urunc/internal/metrics"
)

const (
	containerRootfsMountPath = constants.ContainerRootfsMountPath
	vAccelMountPath          = constants.VAccelMountPath
	// libcontainerDirName is the directory under urunc's root used from libcontainer
	libcontainerDirName string = "libcontainer"
)

// vhostVsockDevice is the host device qemu opens to back the guest's
// vhost-vsock device, which carries the exec agent's transport.
const vhostVsockDevice = "/dev/vhost-vsock"

var ErrQueueProxy = errors.New("this is a queue proxy container")
var ErrNotExistingNS = errors.New("the namespace does not exist")

// Unikontainer holds the data necessary to create, manage and delete unikernel containers
type Unikontainer struct {
	State    *specs.State
	Spec     *specs.Spec
	BaseDir  string
	RootDir  string
	UruncCfg *UruncConfig
	Listener *net.UnixListener
	Conn     *net.UnixConn
	// readyPipe is the read end of the libcontainer-mode ready FIFO, held by
	// "urunc start" between opening it and reading the monitor's outcome.
	readyPipe *os.File
}

// New parses the bundle and creates a new Unikontainer object
func New(bundlePath string, containerID string, rootDir string, cfg *UruncConfig) (*Unikontainer, error) {
	spec, err := loadSpec(bundlePath)
	if err != nil {
		return nil, err
	}

	if spec == nil || spec.Linux == nil {
		return nil, fmt.Errorf("invalid OCI spec: linux section is required")
	}

	containerName := spec.Annotations[annotCRICntrName]
	if containerName == criQueueProxyCntr {
		uniklog.Warn("This is a queue-proxy container. Adding IP env.")
		configFile := filepath.Join(bundlePath, configFilename)
		err = handleQueueProxy(*spec, configFile)
		if err != nil {
			return nil, err
		}
		return nil, ErrQueueProxy
	}

	config, err := GetUnikernelConfig(bundlePath, spec)
	if err != nil {
		return nil, err
	}
	err = config.validateValues()
	if err != nil {
		return nil, err
	}
	// vAccel should be explicitly enabled to accept vAccel annotations.
	// Otherwise fail execution.
	if config.VAccel != "" && !cfg.Runtime.VAccel {
		return nil, fmt.Errorf("%s is set, but vAccel is disabled in the urunc configuration ([runtime] vAccel)", annotVAccel)
	}

	uniklog.Debugf("libcontainer runtime enabled: %t", cfg.Runtime.Libcontainer)

	confMap := config.Map()

	maps.Copy(confMap, cfg.Map())

	containerDir := filepath.Join(rootDir, containerID)
	state := &specs.State{
		Version:     spec.Version,
		ID:          containerID,
		Status:      "creating",
		Pid:         -1,
		Bundle:      bundlePath,
		Annotations: confMap,
	}
	return &Unikontainer{
		BaseDir:  containerDir,
		RootDir:  rootDir,
		Spec:     spec,
		State:    state,
		UruncCfg: cfg,
	}, nil
}

// Get retrieves unikernel data from disk to create a Unikontainer object
func Get(containerID string, rootDir string) (*Unikontainer, error) {
	u := &Unikontainer{}
	containerDir := filepath.Join(rootDir, containerID)
	stateFilePath := filepath.Join(containerDir, stateFilename)
	state, err := loadUnikontainerState(stateFilePath)
	if err != nil {
		return nil, err
	}
	if state.Annotations[annotType] == "" {
		return nil, ErrNotUnikernel
	}
	u.State = state

	spec, err := loadSpec(state.Bundle)
	if err != nil {
		return nil, err
	}
	if spec == nil || spec.Linux == nil {
		return nil, fmt.Errorf("invalid OCI spec: linux section is required")
	}
	u.BaseDir = containerDir
	u.RootDir = rootDir
	u.Spec = spec
	u.UruncCfg = UruncConfigFromMap(state.Annotations)
	uniklog.Debugf("libcontainer runtime enabled: %t", u.UruncCfg.Runtime.Libcontainer)
	return u, nil
}

// InitialSetup sets the Unikernel status as creating,
// creates the Unikernel base directory and
// saves the state.json file with the current Unikernel state
func (u *Unikontainer) InitialSetup() error {
	bundleDir := filepath.Clean(u.State.Bundle)
	rootfsDir := filepath.Clean(u.Spec.Root.Path)
	rootfsDir, err := resolveAgainstBase(bundleDir, rootfsDir)
	if err != nil {
		uniklog.Errorf("could not resolve rootfs directory %s: %v", rootfsDir, err)
		return err
	}

	unikernelPath := u.State.Annotations[annotBinary]
	initrdPath := u.State.Annotations[annotInitrd]
	unikernelType := u.State.Annotations[annotType]
	unikernel, err := unikernels.New(unikernelType)
	if err != nil {
		return err
	}

	// handle guest's rootfs.
	// There are four options:
	// 1. No rootfs for guest
	// 2. Use initrd or a block image inside the container's rootfs
	// 3. Use the devmapper snapshot as a block device for the guest's rootfs
	// 4. Use 9pfs to share the container's rootfs as the guest's rootfs
	// By default, urunc will not set any rootfs for the guest. However,
	// if the respective annotation is set then, depending on the guest
	// (supports block or 9pfs), it will use the supported option. In case
	// both are supported, then the block option will be used by default.
	rootfsParams, err := ChooseRootfs(bundleDir, rootfsDir, u.State.Annotations, u.UruncCfg)
	if err != nil {
		uniklog.Errorf("could not choose guest rootfs: %v", err)
		return err
	}
	uniklog.WithFields(logrus.Fields{
		"rootfs_type": rootfsParams.Type,
		"rootfs_path": rootfsParams.Path,
		"mon_rootfs":  rootfsParams.MonRootfs,
		"mountedPath": rootfsParams.MountedPath,
	}).Debug("guest rootfs params")

	err = os.MkdirAll(rootfsParams.MonRootfs, 0o755)
	if err != nil {
		return fmt.Errorf("failed to create monitor rootfs directory %s: %w", rootfsParams.MonRootfs, err)
	}

	vmmType := u.State.Annotations[annotHypervisor]
	vmm, err := hypervisors.NewVMM(hypervisors.VmmType(vmmType), u.UruncCfg.Monitors)
	if err != nil {
		return err
	}

	defaultMemSizeMB := u.UruncCfg.Monitors[vmmType].DefaultMemoryMB
	memory := monitorMemoryBytes(defaultMemSizeMB, u.Spec.Linux.Resources)
	rfsBuilder, err := u.newRootfsBuilder(rootfsDir, rootfsParams, unikernel, unikernelPath, initrdPath, memory)
	if err != nil {
		return err
	}

	err = rfsBuilder.preSetup()
	if err != nil {
		return fmt.Errorf("pre setup step for rootfs failed: %w", err)
	}

	// A guest on a gateway gets no tap, so its monitor gets neither the
	// tun device nor the capability a tap needs.
	gateway, err := u.gatewayNet()
	if err != nil {
		return err
	}
	tuntap := vmm.UsesTUNTAP() && gateway == nil
	monRes, err := getMonitorResources(rfsBuilder, rootfsParams, vmm, u.UruncCfg.Monitors[vmmType].DataPath, u.Spec.Mounts, tuntap)
	if err != nil {
		return err
	}
	monRes.Rootfs = rootfsParams
	if gateway != nil {
		monRes.GatewayNet = gateway
		monRes.GatewaySocket = u.State.Annotations[annotNetSocket]
	}

	if u.isContainerBoot() {
		// qemu opens /dev/vhost-vsock to back the guest's vhost-vsock device,
		// over which urunc exec reaches the in-guest agent, but it runs in the
		// pivoted monitor rootfs, which has no device nodes of its own. Create
		// just that node there, in both the libcontainer and the plain path.
		vhostDev, err := deviceFromHost(vhostVsockDevice)
		if err != nil {
			return fmt.Errorf("the exec agent of a container boot needs %s on the host: %w", vhostVsockDevice, err)
		}
		monRes.Devices = append(monRes.Devices, vhostDev)
	}

	err = rfsBuilder.postSetup()
	if err != nil {
		return fmt.Errorf("post setup step for rootfs failed: %w", err)
	}

	u.State.Status = specs.StateCreating
	// FIXME: should we really create this base dir
	err = os.MkdirAll(u.BaseDir, 0o755)
	if err != nil {
		return err
	}

	err = saveMonitorResources(u.BaseDir, monRes)
	if err != nil {
		return fmt.Errorf("failed to store monitor resources: %w", err)
	}

	// In libcontainer mode the monitor process runs inside a dedicated rootfs and
	// cannot reach the state directory, so everything it needs is written into that
	// rootfs now.
	// TODO: Switch to fifo
	if u.UruncCfg.Runtime.Libcontainer {
		err = u.writeMonitorSpec(rootfsParams, monRes)
		if err != nil {
			return fmt.Errorf("failed to store the monitor spec: %w", err)
		}
	}

	return u.saveContainerState()
}

// Create sets the Unikernel status as created,
// and saves the given PID in the provided pid file path.
// If pidFilePath is empty, it falls back to the default init.pid path.
func (u *Unikontainer) Create(pid int, pidFilePath string) error {
	path := filepath.Join(u.State.Bundle, initPidFilename)
	if pidFilePath != "" {
		path = pidFilePath
	}
	err := writePidFile(path, pid)
	if err != nil {
		return err
	}
	u.State.Pid = pid
	u.State.Status = specs.StateCreated
	return u.saveContainerState()
}

// SetRunningState sets the Unikernel status as running,
func (u *Unikontainer) SetRunningState() error {
	u.State.Status = specs.StateRunning
	return u.saveContainerState()
}

// monitorResolvConfMount returns the container's own resolv.conf mount, to
// apply in the monitor rootfs as well, for a monitor that serves the guest's
// sockets itself: it installs the whole file in the guest, search domains
// included, so that cluster names resolve as they do in a container, and the
// guest follows the engine's file as a container does. The monitor only
// reads it, so it gets it read-only. The other monitors get none, and neither
// does a container without a resolv.conf.
func monitorResolvConfMount(vmm types.VMM, cntrMounts []specs.Mount) (specs.Mount, bool) {
	if vmm.UsesTUNTAP() {
		return specs.Mount{}, false
	}
	m, ok := resolvConfMount(cntrMounts)
	if !ok {
		return specs.Mount{}, false
	}
	m.Destination = types.ResolvConfPath
	if !slices.Contains(m.Options, "ro") {
		m.Options = append(slices.Clone(m.Options), "ro")
	}
	return m, true
}

// newNetworkManager builds the network manager SetupNet uses. Tests replace
// it with a fake.
var newNetworkManager = network.NewNetworkManager

// SetupNet gives the guest its network. A monitor on a tap gets one created in
// the current network namespace, owned by uid and gid, with the traffic of the
// container's interface redirected to it. Any other monitor opens the guest's
// sockets in that namespace itself, so the interface is left as it is and only
// described, for the monitor to know whether the container has a network at
// all: one started with none gets empty parameters.
func SetupNet(tuntap bool, networkType string, uid, gid uint32) (types.NetDevParams, error) {
	netArgs := types.NetDevParams{}
	if !tuntap {
		iface, err := network.ContainerIface()
		if errors.Is(err, network.ErrNoContainerIface) {
			uniklog.Debug("no interface in the network namespace of the container, the guest gets no network")
			return netArgs, nil
		}
		if err != nil {
			return netArgs, fmt.Errorf("failed to describe the container's interface: %w", err)
		}
		netArgs.IP = iface.IP
		netArgs.Mask = iface.Mask
		netArgs.Gateway = iface.DefaultGateway
		netArgs.MAC = iface.MAC
		netArgs.MTU = iface.MTU
		return netArgs, nil
	}

	uniklog.WithField("network type", networkType).Debug("Retrieved network type")
	netManager, err := newNetworkManager(networkType)
	if err != nil {
		return netArgs, fmt.Errorf("failed to create network manager for %s type: %v", networkType, err)
	}

	networkInfo, err := netManager.NetworkSetup(uid, gid)
	if err != nil {
		if errors.Is(err, network.ErrNoContainerIface) {
			// ctr and similar runtimes give the container no interface.
			uniklog.WithError(err).Info("no network interface in the container's network namespace, the guest boots without a network device")
			return netArgs, nil
		}
		return netArgs, fmt.Errorf("network setup (%s) failed: %w", networkType, err)
	}
	// The no-interface case (ctr) returned above, so a nil error comes with
	// network info.
	if networkInfo != nil {
		netArgs.TapDev = networkInfo.TapDevice
		netArgs.IP = networkInfo.EthDevice.IP
		netArgs.Mask = networkInfo.EthDevice.Mask
		netArgs.Gateway = networkInfo.EthDevice.DefaultGateway
		// The MAC address for the guest network device is the same as the
		// virtual ethernet interface inside the namespace
		netArgs.MAC = networkInfo.EthDevice.MAC
		netArgs.MTU = networkInfo.EthDevice.MTU
	}

	return netArgs, nil
}

// guestNet gives the guest its network: the user-mode gateway's when gateway
// describes one, and SetupNet's otherwise. A guest on a gateway leaves the
// container's network namespace alone: urunc creates no tap there, and
// redirects the traffic of no interface.
func guestNet(gateway *types.NetDevParams, tuntap bool, networkType string, uid, gid uint32) (types.NetDevParams, error) {
	if gateway != nil {
		// An engine that attached the container to a network of its own,
		// through CNI for instance, reports an address and ports the guest
		// does not have.
		iface, err := containerIface()
		if err == nil {
			uniklog.Warnf("the guest is on the network gateway %s, and does not use %s, the interface of the "+
				"container's network namespace, with address %s", gateway.UnixSocket, iface.Interface, iface.IP)
		}
		return *gateway, nil
	}
	return SetupNet(tuntap, networkType, uid, gid)
}

// containerIface describes the interface of the container's network
// namespace. Tests replace it.
var containerIface = network.ContainerIface

// warnGatewayAccess warns when the monitor, now running as user, cannot
// connect to the gateway's socket. Connecting to a unix socket takes write
// permission on it, which its owner decides, and hvi does not fail on a
// socket it cannot reach: it boots the guest on a stub network with no way
// out. A guest whose image runs as a user other than root is the usual case,
// since the gateway's owner rarely gives others write permission on its
// socket.
func warnGatewayAccess(gateway *types.NetDevParams, user specs.User) {
	if gateway == nil {
		return
	}
	err := unix.Access(constants.NetGatewaySocketPath, unix.W_OK)
	if err != nil {
		uniklog.Warnf("the monitor runs as uid %d and cannot connect to the network gateway's socket: %v. "+
			"The guest boots with no network", user.UID, err)
	}
}

// gatewaySocketMount is the bind mount of the gateway's socket into the
// monitor rootfs. It is read-only, which does not stop a connect, since the
// kernel's read-only check skips sockets, and so a source that is no socket
// cannot be written through it.
func gatewaySocketMount(source string) specs.Mount {
	return bindMount(source, constants.NetGatewaySocketPath, true, true, "nosuid", "nodev", "noexec")
}

// mountGatewaySocket binds the gateway's socket into the monitor rootfs. The
// socket's directory is usually its user's, and urunc runs as root, so the
// socket is opened without following a symlink in its place and checked to
// be a socket, and the mount takes what was opened, through /proc/self/fd.
// A symlink swapped in after gatewayNet's check then fails here instead of
// binding whatever file it names.
func mountGatewaySocket(monRootfs, socket string) error {
	fd, err := unix.Open(socket, unix.O_PATH|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return fmt.Errorf("%s: %w", annotNetSocket, &os.PathError{Op: "open", Path: socket, Err: err})
	}
	defer unix.Close(fd)
	var st unix.Stat_t
	err = unix.Fstat(fd, &st)
	if err != nil {
		return fmt.Errorf("%s: %w", annotNetSocket, &os.PathError{Op: "fstat", Path: socket, Err: err})
	}
	if st.Mode&unix.S_IFMT != unix.S_IFSOCK {
		return fmt.Errorf("%s: %s is not a socket", annotNetSocket, socket)
	}
	return applyMount(monRootfs, gatewaySocketMount(fmt.Sprintf("/proc/self/fd/%d", fd)))
}

// gatewayNet returns the network of a guest the netSocket annotation puts on
// a user-mode network gateway, or nil when it names none. The address and
// gateway come from the netAddress and netGateway annotations, since no
// interface of the container's network namespace takes part, and the socket
// is the path the monitor reaches it at in its rootfs.
//
// hvi warns about a socket it cannot reach and boots the guest on a stub
// network of its own, with no way out. A socket that is not there when the
// container is created fails the create instead. So does a symlink in its
// place, which mountGatewaySocket would refuse anyway. The check cannot
// tell a live gateway from the socket file a dead one left, or see the
// gateway stop between create and start: hvi then falls back the same way.
func (u *Unikontainer) gatewayNet() (*types.NetDevParams, error) {
	sock := u.State.Annotations[annotNetSocket]
	if sock == "" {
		return nil, nil
	}
	info, err := os.Lstat(sock)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", annotNetSocket, err)
	}
	if info.Mode().Type() != os.ModeSocket {
		return nil, fmt.Errorf("%s: %s is not a socket", annotNetSocket, sock)
	}
	prefix, err := netip.ParsePrefix(u.State.Annotations[annotNetAddress])
	if err != nil {
		return nil, fmt.Errorf("%s: %w", annotNetAddress, err)
	}
	return &types.NetDevParams{
		IP:         prefix.Addr().String(),
		Mask:       net.IP(net.CIDRMask(prefix.Bits(), 32)).String(),
		Gateway:    u.State.Annotations[annotNetGateway],
		MAC:        gatewayMAC(u.State.ID),
		UnixSocket: constants.NetGatewaySocketPath,
	}, nil
}

// gatewayMAC derives the MAC of a guest on a user-mode network gateway from
// its container ID. Every member of the gateway's switch needs an address of
// its own, and a monitor left to itself gives every guest the same one. The
// ID is unique on the host, and so, short of a hash collision, is the
// address. The first byte marks it locally administered and unicast.
func gatewayMAC(containerID string) string {
	sum := sha256.Sum256([]byte(containerID))
	sum[0] = sum[0]&0xfe | 0x02
	return net.HardwareAddr(sum[:6]).String()
}

// getMonitorResources collects every mount and device required for the monitor's
// execution environment, plus the block parameters passed to the guest.
//
// tuntap says whether the monitor gets a tap, and so the tun device and the
// capability to attach it: one that uses taps gets none when its guest is on
// a user-mode network gateway.
func getMonitorResources(rfs rootfsBuilder, rootfsParams types.RootfsParams, vmm types.VMM, monitorDataPath string, cntrMounts []specs.Mount, tuntap bool) (monitorResources, error) {
	var res monitorResources
	var err error

	res.Mounts, err = mountsForMonitor(vmm.Path(), monitorDataPath)
	if err != nil {
		return res, err
	}
	rootfsMounts, err := rfs.getMounts()
	if err != nil {
		return res, fmt.Errorf("failed to get mounts for monitor rootfs: %w", err)
	}
	res.Mounts = append(res.Mounts, rootfsMounts...)
	if m, ok := monitorResolvConfMount(vmm, cntrMounts); ok {
		res.Mounts = append(res.Mounts, m)
	}

	// Whether the monitor gets a tap is decided here, once, for its devices
	// and for its capabilities.
	res.TUNTAP = tuntap
	res.Devices, err = getMonitorDevices(vmm.UsesKVM(), res.TUNTAP)
	if err != nil {
		return res, fmt.Errorf("failed to get host devices for monitor: %w", err)
	}
	res.BlockArgs, err = rfs.getBlockDevs()
	if err != nil {
		return res, fmt.Errorf("failed to get block devices to attach in sandbox: %w", err)
	}
	blockDevs, err := blockDevNodes(res.BlockArgs, rootfsParams)
	if err != nil {
		return res, fmt.Errorf("failed to get block devices which should be replicated inside monitor's execution environment: %w", err)
	}
	res.Devices = append(res.Devices, blockDevs...)

	res.Sharedfs, err = rfs.getSharedDirs()
	if err != nil {
		return res, fmt.Errorf("failed to get directories to share with sandbox: %w", err)
	}

	res.PreStartCmd = rfs.preStartCmd()
	if extras, ok := rfs.(guestExtras); ok {
		res.VirtiofsExports, res.PreStartCmds = extras.virtiofsExports()
		res.InitrdFiles = extras.initrdFiles()
	}

	return res, nil
}

// newRootfsBuilder constructs the rootfsBuilder matching the selected guest
// rootfs. It is shared by InitialSetup (which gathers the monitor resources)
// and Exec (which performs the per-rootfs actions).  containerRootfs is the
// container's image rootfs and used only in the explicit block-image case,
// because MountedPath is empty and this is the only way to reach the container
// rootfs that holds the image and the boot files.
// TODO: Find a better way for the explicit block image case to reduce arguments.
func (u *Unikontainer) newRootfsBuilder(containerRootfs string, rootfsParams types.RootfsParams, unikernel types.Unikernel, unikernelPath string, initrdPath string, memory uint64) (rootfsBuilder, error) {
	// Select the bind mounts passed to the guest once, for every step of the
	// rootfs setup. Without a guest rootfs, no mount is passed to the guest.
	// TODO handle other types of mounts too
	// The OCI spec makes process optional, and a spec without one runs the
	// guest's process as root.
	var user specs.User
	if u.Spec.Process != nil {
		user = u.Spec.Process.User
	}
	var mounts []specs.Mount
	switch rootfsParams.Type {
	case "block", "initrd", "virtiofs", "9pfs", rootfsOverlayBlock:
		var err error
		mounts, err = onlyBindMounts(u.Spec.Mounts)
		if err != nil {
			return nil, err
		}
	}

	switch rootfsParams.Type {
	case "block":
		return blockRootfs{
			mounts:          mounts,
			monRootfs:       rootfsParams.MonRootfs,
			mountedPath:     rootfsParams.MountedPath,
			containerRootfs: containerRootfs,
			path:            rootfsParams.Path,
			kernelPath:      unikernelPath,
			initrdPath:      initrdPath,
			uruncJSONPath:   uruncJSONFilename,
			guestType:       u.State.Annotations[annotType],
			guest:           unikernel,
			containerBoot:   u.isContainerBoot(),
			bootKernelHost:  u.State.Annotations[annotBootKernel],
			bootInitrdHost:  u.State.Annotations[annotBootInitrd],
		}, nil
	case rootfsOverlayBlock:
		return &overlayBlockRootfs{
			mounts:         mounts,
			mountedPath:    rootfsParams.MountedPath,
			cacheDir:       u.UruncCfg.Runtime.RootfsCache,
			mke2fs:         u.UruncCfg.ExtraBins["mke2fs"].Path,
			vfsdConfig:     u.UruncCfg.ExtraBins["virtiofsd"],
			memory:         memory,
			bootKernelHost: u.State.Annotations[annotBootKernel],
			bootInitrdHost: u.State.Annotations[annotBootInitrd],
			containerUID:   user.UID,
			containerGID:   user.GID,
		}, nil
	case "initrd":
		return initrdRootfs{
			mounts:      mounts,
			mountedPath: rootfsParams.MountedPath,
			initrdPath:  rootfsParams.Path,
			guestType:   u.State.Annotations[annotType],
		}, nil
	case "virtiofs", "9pfs":
		return sharedfsRootfs{
			mounts:         mounts,
			mountedPath:    rootfsParams.MountedPath,
			sfsType:        rootfsParams.Type,
			vfsdConfig:     u.UruncCfg.ExtraBins["virtiofsd"],
			sharedPath:     containerRootfsMountPath,
			memory:         memory,
			bootKernelHost: u.State.Annotations[annotBootKernel],
			bootInitrdHost: u.State.Annotations[annotBootInitrd],
			containerUID:   user.UID,
			containerGID:   user.GID,
		}, nil
	default:
		return noRootfs{
			containerRootfsPath:  rootfsParams.MountedPath,
			annotBlockPath:       u.State.Annotations[annotBlock],
			annotBlockMountPoint: u.State.Annotations[annotBlockMntPoint],
		}, nil
	}
}

// AgentVsockCID returns the guest CID of the in-guest urunit-agent for this
// container. The qemu monitor gives the VM a vhost-vsock device with this CID,
// the agent listens on agentproto.DefaultVsockPort, and urunc exec dials
// (CID, port) over AF_VSOCK. The CID is derived from the container id, exactly
// as the monitor spec derives it.
func (u *Unikontainer) AgentVsockCID() uint32 {
	return uint32(idToGuestCID(u.State.ID)) //nolint:gosec // idToGuestCID returns a small positive CID
}

// AgentTransport describes how urunc exec reaches the in-guest exec agent. The
// agent listens on the same vsock port for every monitor; only the host side of
// the transport differs.
type AgentTransport struct {
	// CID is the guest's vsock context id.
	CID uint32
	// VsockUDS, when set, is the host path of the monitor's hybrid-vsock unix
	// socket: exec connects to it and asks for the agent port with a CONNECT
	// line. firecracker and cloud-hypervisor work this way. When empty (qemu),
	// exec dials AF_VSOCK(CID, port) through the host vhost-vsock.
	VsockUDS string
	// Relay marks VsockUDS as a socket the monitor relays straight to the
	// agent's port, with no CONNECT line. hvi works this way.
	Relay bool
}

// AgentTransportInfo returns how to reach this container's exec agent, derived
// from the same state the monitor used to configure the vsock device.
func (u *Unikontainer) AgentTransportInfo() AgentTransport {
	t := AgentTransport{CID: u.AgentVsockCID()}
	// firecracker, cloud-hypervisor and hvi expose vsock as a host unix socket
	// in the monitor rootfs; qemu uses the host's /dev/vhost-vsock (no socket
	// path).
	switch hypervisors.VmmType(u.State.Annotations[annotHypervisor]) {
	case hypervisors.FirecrackerVmm, hypervisors.CloudHypervisorVmm:
		monRootfs := filepath.Join(filepath.Clean(u.State.Bundle), monitorRootfsDirName)
		t.VsockUDS = filepath.Join(monRootfs, constants.AgentVsockUDSPath)
	case hypervisors.HviVmm:
		monRootfs := filepath.Join(filepath.Clean(u.State.Bundle), monitorRootfsDirName)
		t.VsockUDS = filepath.Join(monRootfs, constants.AgentVsockUDSPath)
		t.Relay = true
	}
	return t
}

// isContainerBoot reports whether the container is a generic container boot:
// an unmodified image booted with the host kernel and boot initrd named by the
// bootKernel and bootInitrd annotations.
func (u *Unikontainer) isContainerBoot() bool {
	return u.State.Annotations[annotBootKernel] != "" && u.State.Annotations[annotBootInitrd] != ""
}

// guestDefaultMemoryMB returns the memory, in MiB, to give a guest when the
// container has no memory limit, 0 leaving it to the monitor. hluk sizes a
// guest by the runtime its rootfs carries, from 64 MiB to 1536 MiB, so a
// default from the urunc configuration would starve the larger runtimes: on
// hyperlight-unikraft only a memory limit of the container sizes the guest.
func guestDefaultMemoryMB(vmmType string, defaultMem uint) uint {
	if hypervisors.VmmType(vmmType) == hypervisors.HyperlightVmm {
		return 0
	}

	return defaultMem
}

// buildMonitorSpec assembles the base MonitorSpec: everything the monitor needs
// that can be derived from the OCI spec, the container's annotations and the
// monitor resources gathered during InitialSetup.
func (u *Unikontainer) buildMonitorSpec(rootfsParams types.RootfsParams, monRes monitorResources) monitorSpec {
	var mSpec monitorSpec

	unikernelType := u.State.Annotations[annotType]
	vmmType := u.State.Annotations[annotHypervisor]
	unikernelVersion := u.State.Annotations[annotVersion]
	unikernelPath := u.State.Annotations[annotBinary]
	initrdPath := u.State.Annotations[annotInitrd]
	snapshotPath := u.State.Annotations[annotSnapshot]

	uniklog.WithFields(logrus.Fields{
		"vmm type":          vmmType,
		"unikernel type":    unikernelType,
		"unikernel version": unikernelVersion,
		"unikernel Path":    unikernelPath,
		"initrd Path":       initrdPath,
		"snapshot Path":     snapshotPath,
	}).Debug("Initialization values")

	defaultVCPUs := u.UruncCfg.Monitors[vmmType].DefaultVCPUs
	if defaultVCPUs < 1 {
		defaultVCPUs = 1
	}
	defaultMemSizeMB := guestDefaultMemoryMB(vmmType, u.UruncCfg.Monitors[vmmType].DefaultMemoryMB)
	socketPath := u.UruncCfg.Monitors[vmmType].SocketPath

	vmmArgs := types.ExecArgs{
		ContainerID:   u.State.ID,
		UnikernelPath: unikernelPath,
		InitrdPath:    initrdPath,
		SnapshotPath:  snapshotPath,
		Seccomp:       true, // Enable Seccomp by default
		MemSizeB:      monitorMemoryBytes(defaultMemSizeMB, u.Spec.Linux.Resources),
		VCPUs:         uint(defaultVCPUs),
		SocketPath:    socketPath,
		Environment:   os.Environ(),
		Ports:         u.State.Annotations[annotHyperlightPorts],
	}

	// Check if container is set to unconfined -- disable seccomp
	if u.Spec.Linux.Seccomp == nil {
		uniklog.Warn("Seccomp is disabled")
		vmmArgs.Seccomp = false
	}

	guest := types.UnikernelParams{
		CmdLine:  u.Spec.Process.Args,
		EnvVars:  u.Spec.Process.Env,
		Monitor:  vmmType,
		Version:  unikernelVersion,
		Hostname: u.Spec.Hostname,
		ProcConf: types.ProcessConfig{
			UID:     u.Spec.Process.User.UID,
			GID:     u.Spec.Process.User.GID,
			WorkDir: u.Spec.Process.Cwd,
		},
		NetDevName: u.State.Annotations[annotNetDev],
		BlkDevName: u.State.Annotations[annotBlkDev],
		Rootfs:     rootfsParams,
		Block:      monRes.BlockArgs,
		// Mirror urunc's own log verbosity onto the guest: only a debug (or more
		// verbose) level lets the guest log fully; otherwise it boots quietly.
		Verbose: verboseGuestLogs(),
	}

	vmmArgs.Sharedfs = monRes.Sharedfs
	vmmArgs.VirtiofsExports = monRes.VirtiofsExports
	guest.InitrdFiles = monRes.InitrdFiles

	if u.isContainerBoot() {
		// Generic container boot: the image ships no kernel, so the monitor
		// boots the host kernel and boot initrd that the rootfs builder mounted
		// into the monitor rootfs. The guest gets a private copy of that initrd
		// carrying this container's urunit configuration, written by the Linux
		// guest builder (see unikernels.Linux) from the mounted one.
		vmmArgs.UnikernelPath = constants.ContainerBootKernelPath
		vmmArgs.InitrdPath = constants.ContainerBootGuestInitrdPath
		guest.ContainerBoot = true
		guest.InitrdPath = constants.ContainerBootInitrdPath
		// The boot initrd starts urunit-agent in the guest. Give the VM a
		// vsock device with a deterministic guest CID, so that urunc exec can
		// dial (CID, agent port) and open exec sessions. vsock accepts many
		// connections, so exec sessions are concurrent and independent. On qemu
		// the host reaches it through /dev/vhost-vsock; firecracker multiplexes
		// vsock over a host unix socket, created at this monitor-rootfs path.
		vmmArgs.AgentVsockCID = idToGuestCID(u.State.ID)
		vmmArgs.AgentVsockUDS = constants.AgentVsockUDSPath
		// The guest is a generic Linux kernel, which runs SMP, so it gets the
		// CPUs the container asked for. A unikernel keeps the monitor default:
		// many run on one CPU whatever the VM has, and a CPU limit meant for a
		// pod should not multiply their vCPUs.
		vmmArgs.VCPUs = monitorVCPUs(defaultVCPUs, u.Spec.Linux.Resources, uint(runtime.NumCPU()))
	}

	mSpec.ContainerID = u.State.ID
	mSpec.UnikernelType = unikernelType
	mSpec.MonitorType = vmmType
	mSpec.MonitorCfg = u.UruncCfg.Monitors[vmmType]
	mSpec.ExecArgs = vmmArgs
	mSpec.GuestParams = guest
	mSpec.PreStartCmd = monRes.PreStartCmd
	mSpec.PreStartCmds = monRes.PreStartCmds
	// A monitor without a tap hands the container's resolv.conf, mounted in
	// its rootfs, to the guest. The others get the nameserver out of it,
	// resolved once here in the builder shared by both the libcontainer and
	// non-libcontainer paths, where the container mount sources are available.
	_, mSpec.ExecArgs.ResolvConf = resolvConfMount(monRes.Mounts)
	if !mSpec.ExecArgs.ResolvConf {
		mSpec.DNSServer = getDNSServer(u.Spec.Mounts)
	}

	mSpec.GatewayNet = monRes.GatewayNet

	return mSpec
}

// setupMonitorRootfs prepares the monitor rootfs: it makes sure the directory
// exists and is mounted with a propagation flag that allows a later pivot, then
// replicates the gathered mounts and devices inside it and gives the monitor a
// console.
func (u *Unikontainer) setupMonitorRootfs(monRootfs string, monRes monitorResources, withTUNTAP bool) error {
	err := os.MkdirAll(monRootfs, 0o755)
	if err != nil {
		return fmt.Errorf("failed to create monitor rootfs directory %s: %w", monRootfs, err)
	}

	// Make sure that rootfs is mounted with the correct propagation
	// flags so we can later pivot if needed.
	err = prepareRoot(monRootfs, u.Spec.Linux.RootfsPropagation)
	if err != nil {
		return err
	}

	err = applyMounts(monRootfs, monRes.Mounts)
	if err != nil {
		return fmt.Errorf("failed to apply rootfs mounts: %w", err)
	}

	if monRes.GatewaySocket != "" {
		err = mountGatewaySocket(monRootfs, monRes.GatewaySocket)
		if err != nil {
			return err
		}
	}

	// setupDevices decides whether to create the TUN/TAP device based on the
	// container's network configuration.
	err = setupDevices(monRootfs, monRes.Devices, withTUNTAP)
	if err != nil {
		return fmt.Errorf("failed to create devices in monitor rootfs: %w", err)
	}

	err = setupConsole(monRootfs)
	if err != nil {
		return fmt.Errorf("failed to setup console: %w", err)
	}

	return nil
}

// nolint:gocyclo
func (u *Unikontainer) Exec(metrics m.Writer) error {
	metrics.Capture(m.TS15)

	// The chosen guest rootfs params, together with the monitor mounts, devices
	// and block args, were gathered and stored in monitor.json during
	// InitialSetup. Load them back here.
	monRes, err := loadMonitorResources(u.BaseDir)
	if err != nil {
		return fmt.Errorf("failed to load monitor resources: %w", err)
	}
	rootfsParams := monRes.Rootfs
	if rootfsParams.MonRootfs == "" {
		uniklog.Errorf("missing metadata for selected rootfs")
		return fmt.Errorf("missing metadata for rootfs preparation")
	}
	uniklog.WithFields(logrus.Fields{
		"rootfs_type": rootfsParams.Type,
		"rootfs_path": rootfsParams.Path,
		"mon_rootfs":  rootfsParams.MonRootfs,
	}).Debug("guest rootfs params")

	ms := u.buildMonitorSpec(rootfsParams, monRes)
	vmmArgs := ms.ExecArgs
	unikernelParams := ms.GuestParams

	// The spec carries the monitor and unikernel by type; rebuild the behaviour
	// objects it refers to, exactly as the monitor process does.
	unikernel, err := unikernels.New(ms.UnikernelType)
	if err != nil {
		return err
	}
	vmm, err := hypervisors.NewVMM(hypervisors.VmmType(ms.MonitorType), u.UruncCfg.Monitors)
	if err != nil {
		return err
	}

	// handle network
	netArgs, err := guestNet(ms.GatewayNet, vmm.UsesTUNTAP(), u.getNetworkType(), u.Spec.Process.User.UID, u.Spec.Process.User.GID)
	if err != nil {
		uniklog.Errorf("failed to setup network: %v", err)
		return err
	}
	metrics.Capture(m.TS16)
	withTUNTAP := netArgs.TapDev != ""
	// SetupNet does not resolve DNS; carry the server resolved at spec build.
	netArgs.DNSServer = ms.DNSServer
	unikernelParams.Net = netArgs
	vmmArgs.Net = netArgs

	err = u.setupMonitorRootfs(rootfsParams.MonRootfs, monRes, withTUNTAP)
	if err != nil {
		return err
	}
	metrics.Capture(m.TS17)

	// vAccel setup
	vAccelType, vAccelSocketPath, rpcAddress, err := resolveVAccelConfig(u.State.Annotations[annotHypervisor], u.State.Annotations)
	if err != nil && !errors.Is(err, ErrVAccelDisabled) {
		return fmt.Errorf("vAccel misconfiguration: %w", err)
	}

	if vAccelType == "vsock" {
		// Remove any existing VACCEL_RPC_ADDRESS and set the new value
		for i, envVar := range unikernelParams.EnvVars {
			if strings.HasPrefix(envVar, "VACCEL_RPC_ADDRESS"+"=") {
				unikernelParams.EnvVars = remove(unikernelParams.EnvVars, i)
				break
			}
		}
		unikernelParams.EnvVars = append(unikernelParams.EnvVars, "VACCEL_RPC_ADDRESS="+rpcAddress)

		// Prepare the guest environment for vAccel vsock communication
		vaccelDevices, err := prepareVSockEnvironment(rootfsParams.MonRootfs, u.State.Annotations[annotHypervisor], vAccelSocketPath)
		if err != nil {
			return fmt.Errorf("failed to prepare the vsock environment: %w", err)
		}
		err = setupDevices(rootfsParams.MonRootfs, vaccelDevices, false)
		if err != nil {
			return fmt.Errorf("failed to create devices in monitor rootfs: %w", err)
		}

		vmmArgs.VAccelType = vAccelType
		vmmArgs.VSockDevPath = vAccelMountPath
		vmmArgs.VSockDevID = idToGuestCID(u.State.ID)
	}

	// pivot
	_, err = findNS(u.Spec.Linux.Namespaces, specs.MountNamespace)
	// Only pivot if a mount namespace entry is actually present in the
	// spec, either to join (err is nil) or to create (err is
	// ErrNotExistingNS). If the entry is missing entirely, no new mount
	// namespace gets created and we have to chroot instead, otherwise
	// pivot_root would run against the caller's own root filesystem.
	withPivot := err == nil || errors.Is(err, ErrNotExistingNS)
	err = changeRoot(rootfsParams.MonRootfs, withPivot)
	if err != nil {
		return err
	}

	// Every rootfs type keeps its boot files under the mount of
	// containerRootfsMountPath, so SecureJoin resolves the image's
	// symlinks against the container's image rootfs. This must run after
	// the pivot and before unikernel.Init/BuildExecCmd, the only consumers
	// of these paths. The exception is a generic container boot, whose boot
	// files come from validated host paths mounted into the monitor rootfs
	// rather than from the image.
	if !unikernelParams.ContainerBoot {
		vmmArgs.UnikernelPath, err = confineToContainerRootfs(vmmArgs.UnikernelPath)
		if err != nil {
			return err
		}
		vmmArgs.InitrdPath, err = confineToContainerRootfs(vmmArgs.InitrdPath)
		if err != nil {
			return err
		}
	}
	vmmArgs.SnapshotPath, err = confineToContainerRootfs(vmmArgs.SnapshotPath)
	if err != nil {
		return err
	}
	unikernelParams.Block, err = confineBlockSources(unikernelParams.Block)
	if err != nil {
		return err
	}

	// unikernel
	// Initialize the unikernel after the pivot so that any file setup it performs
	// (e.g. writing the urunit config into the initrd) operates within the monitor
	// rootfs.
	vmmArgs.Command, err = buildUnikernelCommand(unikernel, unikernelParams)
	if err != nil {
		return err
	}

	// Spawn virtiofsd (when the shared-fs rootfs needs it) while still root: it
	// has to write the shared rootfs on the guest's behalf and to translate the
	// container user onto the host owner of its volumes (see the --translate-uid/
	// --translate-gid options in sharedfsRootfs.preStartCmd), both of which need
	// privileges the monitor no longer has after the drop below. The vhost-user
	// socket it creates is then root-owned; while still root, wait for it and
	// relax its mode so the monitor can connect after dropping to the container
	// user.
	for _, cmd := range append([][]string{monRes.PreStartCmd}, monRes.PreStartCmds...) {
		err = spawnProcess(cmd)
		if err != nil {
			return err
		}
		if sock := vhostSocketPath(cmd); sock != "" {
			if err = waitAndChmodSocket(sock, 0o666, 5*time.Second); err != nil {
				return err
			}
		}
	}

	// The monitor binds its own vsock multiplexer socket, and it does so
	// after the drop below. The rootfs root belongs to root, so give it a
	// directory of its own first, or an image whose user is not root cannot
	// create the socket and the monitor fails to boot.
	if err = makeMonitorSockDir(u.Spec.Process.User); err != nil {
		return err
	}

	// uid/gid
	// Setup uid, gid and additional groups for the monitor process
	err = setupUser(u.Spec.Process.User)
	if err != nil {
		return err
	}
	warnGatewayAccess(ms.GatewayNet, u.Spec.Process.User)

	// Create the socket directory after setupUser, so the monitor's user owns
	// it and a non-root monitor can bind there. The monitor creates the socket.
	if vmm.SupportsControlSocket() && vmmArgs.SocketPath != "" {
		if err = prepareControlSocket(vmmArgs.SocketPath); err != nil {
			return err
		}
	}

	// execute hooks
	// NOTE: StartContainer hooks are supposed to run right before the init of
	// the container. However, in the case of a Linux-based container, the init
	// of the container runs inside the sandbox. Therefore, we have to see how
	// we should treat this hook, because it might refer to operations like
	// ldconfig etc.
	err = u.ExecuteHooks("StartContainer")
	if err != nil {
		return err
	}

	// Build the VMM command once and verify it can be constructed successfully, so
	// we do not report the container as started if command building fails.
	execCmd, err := vmm.BuildExecCmd(vmmArgs, unikernel)
	if err != nil {
		uniklog.WithError(err).Error("failed to build VMM command")
		return err
	}

	// Notify urunc start that the monitor is ready to execute, only after the
	// command builds so a container is never reported started when it cannot be.
	err = u.SendMessage(StartSuccess)
	if err != nil {
		return err
	}

	return execMonitor(metrics, vmm, vmmArgs, execCmd)
}

// confineToContainerRootfs ensures an image-controlled path stays under the
// container rootfs mount at containerRootfsMountPath using secureJoin.  It
// must run after the pivot into the monitor rootfs, when the mount exists. An
// empty path is returned unchanged.
func confineToContainerRootfs(path string) (string, error) {
	if path == "" {
		return "", nil
	}

	confined, err := securejoin.SecureJoin(containerRootfsMountPath, path)
	if err != nil {
		return "", err
	}

	// SecureJoin dereferences symlinks whose targets come from the untrusted
	// container image and can reintroduce characters that validateValues
	// rejected at create time (e.g. "," or "="). Since the confined path is
	// later interpolated unescaped into comma-separated monitor options (e.g.
	// the qemu -drive string), re-validate the resolved path.
	if !allowedPathRe.MatchString(confined) {
		return "", fmt.Errorf("confined path %q must match %s", confined, allowedPathRe.String())
	}

	return confined, nil
}

// buildUnikernelCommand initializes the unikernel with the collected parameters
// and returns its command line.
func buildUnikernelCommand(unikernel types.Unikernel, params types.UnikernelParams) (string, error) {
	err := unikernel.Init(params)
	if errors.Is(err, unikernels.ErrUndefinedVersion) ||
		errors.Is(err, unikernels.ErrVersionParsing) {
		uniklog.WithError(err).Error("an error occurred while initializing the unikernel")
	} else if err != nil {
		return "", err
	}

	return unikernel.CommandString()
}

// confineBlockSources confines the source paths of block images whose source
// lives inside the container's image rootfs under containerRootfsMountPath
// (BlockDevParams.IsExplicit). Real host block devices (the container rootfs
// converted to a block device, or block volumes from mounts) keep their
// absolute device paths. It must run after the pivot into the monitor rootfs,
// when the mount exists for SecureJoin to resolve the image's symlinks.
func confineBlockSources(blocks []types.BlockDevParams) ([]types.BlockDevParams, error) {
	var err error
	for i := range blocks {
		if blocks[i].IsExplicit {
			blocks[i].Source, err = confineToContainerRootfs(blocks[i].Source)
			if err != nil {
				return nil, err
			}
		}
	}

	return blocks, nil
}

// execMonitor runs the monitor's pre-exec setup and finally execve's the monitor.
// It does not return on success:
//
// TODO: The container can still be reported as running if the PreExec step
// (e.g., BPF/seccomp filter setup) fails after the caller reported success. We
// should find a way to handle that case as well.
func execMonitor(metrics m.Writer, vmm types.VMM, execArgs types.ExecArgs, execCmd []string) error {
	uniklog.Debug("calling vmm execve")
	metrics.Capture(m.TS18)
	// Perform any monitor-specific pre-exec setup (e.g., seccomp filters for HVT).
	err := vmm.PreExec(execArgs)
	if err != nil {
		uniklog.WithError(err).Error("failed to perform pre-exec setup")
		return err
	}

	// Execute the VMM using the command we built earlier.
	uniklog.WithField("command", execCmd).Debug("Ready to execve VMM")
	return syscall.Exec(vmm.Path(), execCmd, execArgs.Environment) //nolint: gosec
}

// makeMonitorSockDir creates the directory the monitor binds its own sockets
// in and hands it to the user the monitor will run as.
//
// # Errors
//
// Errors if the directory cannot be created, or its ownership not set.
func makeMonitorSockDir(user specs.User) error {
	dir := constants.MonitorSockDir
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("could not create %s: %w", dir, err)
	}
	if err := os.Chown(dir, int(user.UID), int(user.GID)); err != nil {
		return fmt.Errorf("could not give %s to %d:%d: %w", dir, user.UID, user.GID, err)
	}
	return nil
}

func setupUser(user specs.User) error {
	runtime.LockOSThread()
	// Set the user for the current go routine to exec the Monitor
	AddGidsLen := len(user.AdditionalGids)
	if AddGidsLen > 0 {
		err := unix.Setgroups(convertUint32ToIntSlice(user.AdditionalGids, AddGidsLen))
		if err != nil {
			return fmt.Errorf("could not set Additional groups %v : %v", user.AdditionalGids, err)
		}
	}

	err := unix.Setgid(int(user.GID))
	if err != nil {
		return fmt.Errorf("could not set gid %d: %v", user.GID, err)
	}

	err = unix.Setuid(int(user.UID))
	if err != nil {
		return fmt.Errorf("could not set uid %d: %v", user.UID, err)
	}

	return nil
}

// monitorRootfs returns the host path of the monitor's rootfs: the separate
// one under the bundle if it exists, else the container's own rootfs.
func (u *Unikontainer) monitorRootfs() string {
	bundleDir := filepath.Clean(u.State.Bundle)
	rootfsDir := filepath.Clean(u.Spec.Root.Path)
	if !filepath.IsAbs(rootfsDir) {
		rootfsDir = filepath.Join(bundleDir, rootfsDir)
	}
	monRootfs := filepath.Join(bundleDir, monitorRootfsDirName)
	if _, err := os.Stat(monRootfs); err == nil {
		return monRootfs
	}
	return rootfsDir
}

// removeControlSocket deletes the monitor's control socket. It skips a missing
// path and never deletes a non-socket file.
func (u *Unikontainer) removeControlSocket(socketPath string) error {
	sockRealPath, err := securejoin.SecureJoin(u.monitorRootfs(), socketPath)
	if err != nil {
		return err
	}
	info, err := os.Lstat(sockRealPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if info.Mode()&os.ModeSocket == 0 {
		return nil
	}
	return os.Remove(sockRealPath)
}

// prepareControlSocket creates the directory of the monitor's control socket.
// A guest stopped gracefully takes its monitor down with it, and nothing
// removes the socket then, so a socket found there is a leftover and goes.
// Anything else at socketPath is left for the monitor's bind to fail on.
func prepareControlSocket(socketPath string) error {
	sockDir := filepath.Dir(socketPath)
	if err := os.MkdirAll(sockDir, 0o700); err != nil {
		return fmt.Errorf("failed to create control socket directory %q: %w", sockDir, err)
	}
	info, err := os.Lstat(socketPath)
	if err != nil || info.Mode()&os.ModeSocket == 0 {
		return nil
	}
	if err = os.Remove(socketPath); err != nil {
		return fmt.Errorf("failed to remove stale control socket %q: %w", socketPath, err)
	}
	return nil
}

// openControlSocket opens the monitor's control socket, for this root process
// to dial through /proc/self/fd. The monitor owns its rootfs, so the socket is
// opened inside it: a symlink swapped in at socketPath cannot point the dial
// at a socket outside it.
func (u *Unikontainer) openControlSocket(socketPath string) (*os.File, error) {
	sock, err := pathrs.OpenInRoot(u.monitorRootfs(), socketPath)
	if err != nil {
		return nil, err
	}
	var st unix.Stat_t
	if err = unix.Fstat(int(sock.Fd()), &st); err != nil {
		sock.Close()
		return nil, err
	}
	if st.Mode&unix.S_IFMT != unix.S_IFSOCK {
		sock.Close()
		return nil, fmt.Errorf("%s is not a socket", socketPath)
	}
	return sock, nil
}

// Signal sends a specified signal to container's init.
func (u *Unikontainer) Signal(signal unix.Signal) error {
	return u.SignalWith(signal, nil)
}

// GuestSignaller delivers a signal to the init of a running guest, the
// supervisor of a generic container boot, from the host.
type GuestSignaller func(unix.Signal) error

// ErrGuestSignalUnconfirmed is what a GuestSignaller returns when the guest's
// agent took the signal request but ended the session before answering. The
// guest init stops the agent as soon as the application exits, and syncs its
// disks and powers off after that, so a stop that worked often ends this way.
var ErrGuestSignalUnconfirmed = errors.New("the guest agent ended the session before answering")

// guestShutdownGrace bounds how long SignalWith waits for the monitor to exit
// after ErrGuestSignalUnconfirmed, before it signals the monitor itself.
var guestShutdownGrace = 5 * time.Second

// monitorGone reports whether the process pid has exited: it no longer
// exists, or it is a zombie that its parent has not reaped yet.
func monitorGone(pid int) bool {
	if err := unix.Kill(pid, 0); errors.Is(err, unix.ESRCH) {
		return true
	}
	stat, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat"))
	if err != nil {
		return errors.Is(err, os.ErrNotExist)
	}
	// The state follows the command name, which is in parentheses and may
	// itself contain ") ", so the last one ends it.
	end := bytes.LastIndex(stat, []byte(") "))
	return end >= 0 && end+2 < len(stat) && stat[end+2] == 'Z'
}

// waitMonitorGone waits up to timeout for the process pid to exit and
// reports whether it did.
func waitMonitorGone(pid int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		if monitorGone(pid) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// SignalWith sends signal to the container's init. For a generic container
// boot, guest delivers it to the guest's init, which hands it to the
// application. The application then exits, and the guest syncs its disks
// and powers off, which ends the monitor. The monitor itself gets the signal
// only for SIGKILL, for any other container, or when guest is nil or fails.
// When guest returns ErrGuestSignalUnconfirmed, the monitor gets the signal
// only if it is still running after guestShutdownGrace. Signalling it at once
// would end the guest before it synced its disks.
func (u *Unikontainer) SignalWith(signal unix.Signal, guest GuestSignaller) error {
	// A monitor that never started has no pid, and kill(2) reads a pid <= 0
	// as a process group. There is nothing to signal.
	if u.State.Pid <= 0 {
		uniklog.Debugf("container %s has no monitor pid (%d), not signalling", u.State.ID, u.State.Pid)
		return nil
	}

	vmmType := u.State.Annotations[annotHypervisor]
	vmm, err := hypervisors.NewVMM(hypervisors.VmmType(vmmType), u.UruncCfg.Monitors)
	if err != nil {
		return err
	}

	socketPath := u.UruncCfg.Monitors[vmmType].SocketPath
	hasSocket := socketPath != "" && vmm.SupportsControlSocket()

	delivered := false
	if guest != nil && signal != unix.SIGKILL && u.isContainerBoot() {
		err = guest(signal)
		switch {
		case err == nil:
			delivered = true
		case errors.Is(err, ErrGuestSignalUnconfirmed) && waitMonitorGone(u.State.Pid, guestShutdownGrace):
			uniklog.WithError(err).Debugf("the guest powered off after signal %d", signal)
			delivered = true
		default:
			uniklog.WithError(err).Warnf("could not hand signal %d to the guest init; signalling the monitor", signal)
		}
	}
	if !delivered {
		// The monitor may turn the signal into a request to the guest through
		// its control socket. Without the socket it still gets the signal.
		ctrlSock := ""
		if hasSocket {
			sock, sockErr := u.openControlSocket(socketPath)
			if sockErr != nil {
				uniklog.Debugf("signalling without the control socket: %v", sockErr)
			} else {
				defer sock.Close()
				ctrlSock = fmt.Sprintf("/proc/self/fd/%d", sock.Fd())
			}
		}

		if err = vmm.Signal(u.State.Pid, signal, ctrlSock); err != nil {
			return err
		}
	}

	// A SIGKILL leaves no monitor behind, so its socket goes too. A monitor
	// stopped otherwise may still be running; prepareControlSocket removes
	// what it leaves before the next monitor binds. Best-effort: a failure
	// must not fail the signal.
	if signal == unix.SIGKILL && hasSocket {
		if rmErr := u.removeControlSocket(socketPath); rmErr != nil {
			uniklog.Warnf("failed to remove control socket: %v", rmErr)
		}
	}

	return nil
}

// Kill stops the VMM process, first by asking the VMM struct to stop
// and consequently by killing the process described in u.State.Pid.
// It returns once the monitor has exited and leaves the release of the
// container's resources, including its network, to Delete.
func (u *Unikontainer) Kill() error {
	// A monitor that never started has no pid and nothing to stop.
	if u.State.Pid <= 0 {
		uniklog.Debugf("container %s has no monitor pid (%d), nothing to kill", u.State.ID, u.State.Pid)
		return nil
	}

	// get a new vmm
	vmmType := u.State.Annotations[annotHypervisor]
	vmm, err := hypervisors.NewVMM(hypervisors.VmmType(vmmType), u.UruncCfg.Monitors)
	if err != nil {
		return err
	}

	return vmm.Stop(u.State.Pid)
}

// Delete releases the resources of a stopped container and removes its base
// directory. The resources that outlive the monitor are released before the
// base directory is removed, so a failed delete can be retried. With force, a
// failure to release them is only logged, since a forced delete is the last
// chance to remove the container.
// This function should be called only from a locked thread
// (i.e. runtime. LockOSThread()) because it joins a network namespace
func (u *Unikontainer) Delete(force bool) error {
	if u.isRunning() {
		return fmt.Errorf("cannot delete running container: %s", u.State.ID)
	}

	// In libcontainer mode, tear down the monitor's libcontainer state and cgroup.
	// Like runc.
	if u.UruncCfg.Runtime.Libcontainer {
		err := u.destroyLibcontainer()
		if err != nil {
			return err
		}
	}

	// In Kubernetes the pod's network namespace outlives the container, and
	// so does the tap device of the monitor. Remove it, so a container
	// restarted in the same pod can set up its network.
	err := u.cleanupNetwork()
	if err != nil {
		if !force {
			return fmt.Errorf("failed to cleanup network: %w", err)
		}
		uniklog.Warnf("failed to cleanup network: %v", err)
	}

	// Restore the block volume mounts that were unmounted during create,
	// so their sources become discoverable by future containers. Do it in
	// a best-effort way, since a failure to restore a mount should not
	// prevent the deletion of the container.
	monRes, err := loadMonitorResources(u.BaseDir)
	if err != nil {
		uniklog.Errorf("failed to load monitor resources: %v", err)
	}

	err = restoreBlockVolumes(monRes.BlockArgs)
	if err != nil {
		uniklog.Errorf("failed to restore block volume mounts: %v", err)
	}

	// The monitor rootfs lives under the bundle. Its mounts went away with the
	// monitor's mount namespace, so only the directory tree itself is left.
	monRootfs := filepath.Join(filepath.Clean(u.State.Bundle), monitorRootfsDirName)
	err = os.RemoveAll(monRootfs)
	if err != nil {
		return fmt.Errorf("failed to remove the monitor rootfs %s: %w", monRootfs, err)
	}

	return os.RemoveAll(u.BaseDir)
}

// cleanupNetwork removes the urunc tap devices, along with their tc rules,
// from the sandbox's network namespace. Only a namespace that the container
// joins by path can outlive the monitor and that is why we join the network
// namespace only if a path was specified. If we had to create the network
// namespace, then it will get removed when the monitor process exits (along
// with the tap devices).
// This function should be called only from a locked thread
// (i.e. runtime. LockOSThread())
func (u *Unikontainer) cleanupNetwork() error {
	netNsPath := ""
	for _, ns := range u.Spec.Linux.Namespaces {
		if ns.Type == specs.NetworkNamespace {
			netNsPath = ns.Path
			break
		}
	}
	if netNsPath == "" {
		return nil
	}
	err := checkValidNsPath(netNsPath)
	if errors.Is(err, ErrNotExistingNS) {
		// Most probably the sandbox is dead and the namespace
		// has been destroyed, along with the tap devices.
		uniklog.Infof("could not find sandbox's network namespace %s", netNsPath)
		return nil
	}
	if err != nil {
		return err
	}

	return removeTapsInNetNs(netNsPath)
}

// removeTapsInNetNs cleans up the tap devices in the network namespace
// defined by the path of the respective argument.
// This function should be called only from a locked thread
// (i.e. runtime. LockOSThread())
func removeTapsInNetNs(netNsPath string) error {
	origFd, err := unix.Open("/proc/thread-self/ns/net", unix.O_RDONLY|unix.O_CLOEXEC, 0)
	if err != nil {
		return fmt.Errorf("error opening current network namespace: %w", err)
	}
	defer unix.Close(origFd)

	fd, err := unix.Open(netNsPath, unix.O_RDONLY|unix.O_CLOEXEC, 0)
	if err != nil {
		return fmt.Errorf("error opening namespace path: %w", err)
	}
	defer unix.Close(fd)

	uniklog.WithFields(logrus.Fields{
		"path": netNsPath,
	}).Debug("Joining network namespace")

	err = unix.Setns(fd, unix.CLONE_NEWNET)
	if err != nil {
		return fmt.Errorf("error joining namespace: %w", err)
	}

	retErr := network.CleanupAllUruncTaps()
	err = unix.Setns(origFd, unix.CLONE_NEWNET)
	if err != nil {
		retErr = errors.Join(retErr, fmt.Errorf("error returning to the original network namespace: %w", err))
	}

	return retErr
}

// Saves current Unikernel state as baseDir/state.json for later use
func (u *Unikontainer) saveContainerState() error {
	// Propagate all annotations from spec to state to solve nerdctl hooks errors.
	// For more info: https://github.com/containerd/nerdctl/issues/133
	for key, value := range u.Spec.Annotations {
		if strings.HasPrefix(key, annotUruncPrefix) {
			continue
		}
		if _, ok := u.State.Annotations[key]; !ok {
			u.State.Annotations[key] = value
		}
	}

	data, err := json.Marshal(u.State)
	if err != nil {
		return err
	}

	stateName := filepath.Join(u.BaseDir, stateFilename)
	return os.WriteFile(stateName, data, 0o644) //nolint: gosec
}

// getHooksByName returns the hooks for a given lifecycle stage
func (u *Unikontainer) getHooksByName(name string) []specs.Hook {
	switch name {
	case "CreateRuntime":
		return u.Spec.Hooks.CreateRuntime
	case "CreateContainer":
		return u.Spec.Hooks.CreateContainer
	case "StartContainer":
		return u.Spec.Hooks.StartContainer
	case "Poststart":
		return u.Spec.Hooks.Poststart
	case "Poststop":
		return u.Spec.Hooks.Poststop
	default:
		uniklog.Warnf("Unsupported hook %s", name)
		return nil
	}
}

func (u *Unikontainer) ExecuteHooks(name string) error {
	if u.Spec.Hooks == nil {
		return nil
	}

	hooks := u.getHooksByName(name)
	uniklog.Debugf("Executing %d %s hooks", len(hooks), name)

	s, err := json.Marshal(u.State)
	if err != nil {
		return err
	}

	for i := range hooks {
		uniklog.WithFields(logrus.Fields{
			"id":   u.State.ID,
			"name": name,
			"path": hooks[i].Path,
			"args": hooks[i].Args,
		}).Debug("Executing hook")

		err := executeHook(hooks[i], s)
		if err != nil {
			uniklog.WithFields(logrus.Fields{
				"id":    u.State.ID,
				"name":  name,
				"path":  hooks[i].Path,
				"args":  hooks[i].Args,
				"error": err,
			}).Error("Executing hook failed")
			return fmt.Errorf("failed to execute %s hook: %w", name, err)
		}
	}
	return nil
}

// loadUnikontainerState returns a specs.State object containing the info
// found in stateFilePath
func loadUnikontainerState(stateFilePath string) (*specs.State, error) {
	var state specs.State
	data, err := os.ReadFile(stateFilePath)
	if err != nil {
		return nil, err
	}

	err = json.Unmarshal(data, &state)
	if err != nil {
		return nil, err
	}
	return &state, nil
}

// nolint:gocyclo
// FormatNsenterInfo encodes namespace info in netlink binary format
// as a io.Reader, in order to send the info to nsenter.
// The implementation is inspired from:
// https://github.com/opencontainers/runc/blob/c8737446d2f99c1b7f2fcf374a7ee5b4519b2051/libcontainer/container_linux.go#L1047
func (u *Unikontainer) FormatNsenterInfo() (rdr io.Reader, retErr error) {
	r := nl.NewNetlinkRequest(int(initMsg), 0)

	// Our custom messages cannot bubble up an error using returns, instead
	// they will panic with the specific error type, netlinkError. In that
	// case, recover from the panic and return that as an error.
	defer func() {
		if r := recover(); r != nil {
			if e, ok := r.(netlinkError); ok {
				retErr = e.error
			} else {
				panic(r)
			}
		}
	}()

	const numNS = 8
	var writePaths bool
	var writeFlags bool
	var cloneFlags uint32
	var nsPaths [numNS]string // We have 8 namespaces right now
	// We need to set the namespace paths in a specific order.
	// The order should be: user, ipc, uts, net, pid, mount, cgroup, time
	// Therefore, the first element of the above array holds the path of user
	// namespace, while the last element, the time namespace path
	// Order does not matter in clone flags
	for _, ns := range u.Spec.Linux.Namespaces {
		// If the path is empty, then we have to create it.
		// Otherwise, we store the path to the respective element
		// of the array.
		switch ns.Type {
		// Comment out User namespace for the time being and just ignore them
		// They require better handling for cleaning up and we will address
		// it in another iteration.
		// TODO User namespace
		// case specs.UserNamespace:
		// 	if ns.Path == "" {
		// 		cloneFlags |= unix.CLONE_NEWUSER
		// 	} else {
		// 		err := checkValidNsPath(ns.Path)
		// 		if err == nil {
		// 			nsPaths[0] = "user:" + ns.Path
		// 		} else {
		// 			return nil, err
		// 		}
		// 	}
		case specs.IPCNamespace:
			if ns.Path == "" {
				cloneFlags |= unix.CLONE_NEWIPC
			} else {
				err := checkValidNsPath(ns.Path)
				if err == nil {
					nsPaths[1] = "ipc:" + ns.Path
				} else {
					return nil, err
				}
			}
		case specs.UTSNamespace:
			if ns.Path == "" {
				cloneFlags |= unix.CLONE_NEWUTS
			} else {
				err := checkValidNsPath(ns.Path)
				if err == nil {
					nsPaths[2] = "uts:" + ns.Path
				} else {
					return nil, err
				}
			}
		case specs.NetworkNamespace:
			if ns.Path == "" {
				cloneFlags |= unix.CLONE_NEWNET
			} else {
				err := checkValidNsPath(ns.Path)
				if err == nil {
					nsPaths[3] = "net:" + ns.Path
				} else {
					return nil, err
				}
			}
		case specs.PIDNamespace:
			if ns.Path == "" {
				cloneFlags |= unix.CLONE_NEWPID
			} else {
				err := checkValidNsPath(ns.Path)
				if err == nil {
					nsPaths[4] = "pid:" + ns.Path
				} else {
					return nil, err
				}
			}
		case specs.MountNamespace:
			if ns.Path == "" {
				cloneFlags |= unix.CLONE_NEWNS
			} else {
				err := checkValidNsPath(ns.Path)
				if err == nil {
					nsPaths[5] = "mnt:" + ns.Path
				} else {
					return nil, err
				}
			}
		case specs.CgroupNamespace:
			if ns.Path == "" {
				cloneFlags |= unix.CLONE_NEWCGROUP
			} else {
				err := checkValidNsPath(ns.Path)
				if err == nil {
					nsPaths[6] = "cgroup:" + ns.Path
				} else {
					return nil, err
				}
			}
		case specs.TimeNamespace:
			if ns.Path == "" {
				cloneFlags |= unix.CLONE_NEWTIME
			} else {
				err := checkValidNsPath(ns.Path)
				if err == nil {
					nsPaths[7] = "time:" + ns.Path
				} else {
					return nil, err
				}
			}
		default:
			uniklog.Warnf("Unsupported namespace: %s. It will get ignored", ns.Type)
		}
		if ns.Path == "" {
			writeFlags = true
		} else {
			writePaths = true
		}
	}

	if writeFlags {
		r.AddData(&int32msg{
			Type:  cloneFlagsAttr,
			Value: uint32(cloneFlags),
		})
	}

	var nsBuf bytes.Buffer
	if writePaths {
		for i := 0; i < numNS; i++ {
			if nsPaths[i] != "" {
				if nsBuf.Len() > 0 {
					nsBuf.WriteString(",")
				}
				nsBuf.WriteString(nsPaths[i])
			}
		}

		r.AddData(&bytemsg{
			Type:  nsPathsAttr,
			Value: nsBuf.Bytes(),
		})

	}

	// Setup uid/gid mappings only in the case we need to create a new
	// user namespace. As far as I understand (and I might be very wrong),
	// we can set up the uid/gid mappings only once in a user namespace.
	// Therefore, if we enter a user namespace and try to set the uid/gid
	// mappings, we will get EPERM. Therefore, it is important to note that
	// according to runc, when the config instructs us to use an existing
	// user namespace, the uid/gid mappings should be empty and hence
	// inherit the ones that are already set. Check:
	// https://github.com/opencontainers/runc/blob/e0e22d33eabc4dc280b7ca0810ed23049afdd370/libcontainer/specconv/spec_linux.go#L1036

	// TODO: Add it when we add user namespaces
	// if nsPaths[0] == "" {
	// 	// write uid mappings
	// 	if len(u.Spec.Linux.UIDMappings) > 0 {
	// 		// TODO: Rootless
	// 		b, err := encodeIDMapping(u.Spec.Linux.UIDMappings)
	// 		if err != nil {
	// 			return nil, err
	// 		}
	// 		r.AddData(&bytemsg{
	// 			Type:  uidmapAttr,
	// 			Value: b,
	// 		})
	// 	}
	// 	// write gid mappings
	// 	if len(u.Spec.Linux.GIDMappings) > 0 {
	// 		b, err := encodeIDMapping(u.Spec.Linux.GIDMappings)
	// 		if err != nil {
	// 			return nil, err
	// 		}
	// 		r.AddData(&bytemsg{
	// 			Type:  gidmapAttr,
	// 			Value: b,
	// 		})
	// 		// TODO: Rootless
	// 	}
	// }

	return bytes.NewReader(r.Serialize()), nil
}

// CreateListener creates a new listener over a Unix socket.
// If the caller is reexec then the new listener will refer to the
// ReexecSock, the socket that holds messages from urunc instances to the reexec process
// If it is not the reexec process then the listener will refer to the
// uruncSock, the socket that holds messages from reexec to urunc instances
func (u *Unikontainer) CreateListener(isReexec bool) error {
	// In libcontainer mode the start side reads the monitor's outcome from a FIFO
	// in the state dir, whose write end the monitor inherited from create.
	if !isReexec && u.UruncCfg.Runtime.Libcontainer {
		return u.openReadReadyPipe()
	}

	sockAddr := getUruncSockAddr(u.BaseDir)
	if isReexec {
		sockAddr = getReexecSockAddr(u.BaseDir)
	}

	listener, err := createListener(sockAddr, true)
	if err != nil {
		uniklog.WithError(err).Errorf("failed to create listener at %s", sockAddr)
		return fmt.Errorf("failed to create listener at %s: %w", sockAddr, err)
	}

	u.Listener = listener

	return nil
}

// DestroyListener destroys an existing listener over a socket
func (u *Unikontainer) DestroyListener(isReexec bool) error {
	if !isReexec && u.UruncCfg.Runtime.Libcontainer {
		return u.closeReadReadyPipe()
	}

	sockAddr := getUruncSockAddr(u.BaseDir)
	if isReexec {
		sockAddr = getReexecSockAddr(u.BaseDir)
	}
	listener := u.Listener

	// NOTE: In Go, Close() will also unlink the unix socket.
	err := listener.Close()
	if err != nil {
		uniklog.WithError(err).Errorf("failed to close listener at %s", sockAddr)
		err = fmt.Errorf("failed to close listener at %s: %w", sockAddr, err)
	}

	return err
}

// CreateConn opens a new connection to a unix socket.
// If the caller is reexec then the new connection will refer to the
// uruncSock, the socket that holds messages from reexec to urunc instances
// If it is not the reexec process then the connection will refer to the
// ReexecSock, the socket that holds messages from urunc instances to the reexec process
func (u *Unikontainer) CreateConn(isReexec bool) error {
	sockAddr := getReexecSockAddr(u.BaseDir)
	if isReexec {
		sockAddr = getUruncSockAddr(u.BaseDir)
	}

	conn, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: sockAddr, Net: "unix"})
	if err != nil {
		uniklog.WithError(err).Errorf("failed to create connection to unix socket %s", sockAddr)
		return fmt.Errorf("failed to create connection to unix socket %s: %w", sockAddr, err)
	}

	u.Conn = conn

	return nil
}

// DestroyListenerReexec destroys an existing listener over a socket
func (u *Unikontainer) DestroyConn(isReexec bool) error {
	sockAddr := getReexecSockAddr(u.BaseDir)
	if isReexec {
		sockAddr = getUruncSockAddr(u.BaseDir)
	}
	conn := u.Conn

	err := conn.Close()
	if err != nil {
		uniklog.WithError(err).Errorf("failed to close connection to unix socket %s", sockAddr)
		return fmt.Errorf("failed to close connection to unix socket %s: %w", sockAddr, err)
	}

	return nil
}

// AwaitMessage waits for a specific message in the listener of unikontainer instance
func (u *Unikontainer) AwaitMsg(msg IPCMessage) error {
	// In libcontainer mode the monitor reports over the ready FIFO.
	if u.UruncCfg.Runtime.Libcontainer {
		return u.awaitReadyPipe()
	}
	return AwaitMessage(u.Listener, msg)
}

// SendMessage sends message over the active connection
func (u *Unikontainer) SendMessage(message IPCMessage) error {
	conn := u.Conn
	_, err := conn.Write([]byte(message))
	if err != nil {
		uniklog.WithError(err).Errorf("failed to send message %s", message)
		return fmt.Errorf("failed to send message %s over active connection: %w", message, err)
	}

	return nil
}

// isRunning returns true if the PID is alive or hedge.ListVMs returns our containerID
func (u *Unikontainer) isRunning() bool {
	vmmType := hypervisors.VmmType(u.State.Annotations[annotHypervisor])
	if vmmType != hypervisors.HedgeVmm {
		// A monitor that never started has no pid. Probing a pid <= 0
		// would probe a process group and find it alive.
		if u.State.Pid <= 0 {
			return false
		}
		return syscall.Kill(u.State.Pid, syscall.Signal(0)) == nil
	}
	hedge := hypervisors.Hedge{}
	state := hedge.VMState(u.State.ID)
	return state == "running"
}

// getNetworkType checks if current container is a knative user-container
func (u Unikontainer) getNetworkType() string {
	if u.Spec.Annotations[annotCRICntrName] == criUserCntr {
		return "static"
	}
	return "dynamic"
}
