# Monitors

One of the main goals of `urunc` is to be a generic OCI unikernel runtime for
various unikernel frameworks and similar technologies. In order to achieve
that, we want to support as many virtual machine monitors and other
types of sandboxing mechanisms as possible, such as user-space monitors based on
[seccomp](https://en.wikipedia.org/wiki/Seccomp).

In this document, we will go through the current state of `urunc`'s support for
virtual machine monitors and monitors that utilize software-based isolation
technologies. We will provide a brief description about them, along with
installation instructions and a few comments regarding their integration with
`urunc`.

!!! note

    In general, `urunc` expects all supported sandbox monitors to be available
    somewhere in the `$PATH`. Otherwise, their path can be set in the `path` field
    of [`urunc`'s configuration](configuration.md#monitor-fields).

`urunc` creates a minimal execution environment for each monitor, which by
default contains no host libraries. Therefore, we strongly recommend the
use of statically linked monitors. See the [monitors-build
releases](https://github.com/urunc-dev/monitors-build/releases) for how to
build and obtain statically linked binaries. Alternatively, each monitor can be
installed following its respective guide below.

## Virtual Machine Monitors (VMMs)

VMMs use hardware-assisted virtualization technologies in order to create a
Virtual Machine (VM) where a guest OS will execute. It is one of the most
widely used technologies for providing strong isolation in multi-tenant
environments. For the time being `urunc` supports 6 types of such VMMs: 1)
[QEMU](https://www.qemu.org/), 2)
[Firecracker](https://firecracker-microvm.github.io/), 3)
[Cloud Hypervisor](https://www.cloudhypervisor.org/), 4)
[Solo5-hvt](https://github.com/Solo5/solo5), 5)
[Hyperlight](https://github.com/hyperlight-dev/hyperlight) and 6)
[hvi](https://github.com/brig-sh/hvi-vmm).

### QEMU

[QEMU](https://www.qemu.org/) (Quick Emulator) is an open-source virtualization
platform that enables the emulation of various hardware architectures. By
leveraging Linux's KVM, [QEMU](https://www.qemu.org/) is able to create VMs and
manage their execution.  Some of the biggest advantages of
[QEMU](https://www.qemu.org/) are the mature and stable interface and codebase.
In addition, [QEMU](https://www.qemu.org/) supports various paravirtual
devices, mostly based on
[VirtIO](https://docs.oasis-open.org/virtio/virtio/v1.2/virtio-v1.2.html) and
allows the direct use of the host's devices with passthrough.

#### Installing QEMU

We can easily install [QEMU](https://www.qemu.org/) through almost all package
managers. For more details check [QEMU's download
page](https://www.qemu.org/download#linux). For instance, in the case of
Ubuntu, we can simply run the following command:

```bash
sudo apt-get install qemu-system
```

With the above installation process, the QEMU binary is dynamically linked, so
its shared libraries need to be listed in the `host_libs` field of [`urunc`'s
configuration](configuration.md#monitor-fields). Moreover, regardless of how it
was built, QEMU needs its data files (e.g. BIOS), listed one by one or as the
single directory with all of them, in the `data_files` field.

#### QEMU and `urunc`

In the case of [QEMU](https://www.qemu.org/), `urunc` makes use of its
`virtio-net` device to provide network support for the unikernel through a tap
device. In addition, `urunc` can leverage [QEMU](https://www.qemu.org/)'s
initrd option in order to provide the Unikernel with an initial RamFS
(initramfs). However, [QEMU](https://www.qemu.org/) supports various ways to
provide storage in VMs such as block devices through virtio-blk,
shared-fs through 9pfs, virtiofs and initramfs.

`urunc` supports all the above options, but the available ones depend on the
guest. Block devices can be used with Linux and FreeBSD, 9pfs
with Unikraft, Linux and FreeBSD, and virtiofs only with Linux. The initramfs
can be used with Unikraft, Linux and Hermit.

Supported guests with `urunc`:

- [Unikraft](unikernel-support.md#unikraft)
- [MirageOS](unikernel-support.md#mirage)
- [Mewz](unikernel-support.md#mewz)
- [Linux](unikernel-support.md#linux)
- [Hermit](unikernel-support.md#hermit)
- [FreeBSD](unikernel-support.md#freebsd)

An example unikernel:

```bash
sudo nerdctl run --rm -ti --runtime io.containerd.urunc.v2 \
    harbor.nbfc.io/nubificus/urunc/nginx-qemu-unikraft-initrd:latest
```

### Firecracker { #aws-firecracker }

AWS [Firecracker](https://firecracker-microvm.github.io/) is an open-source
virtualization technology developed by Amazon Web Services (AWS) that is
designed to run serverless workloads efficiently.
[Firecracker](https://firecracker-microvm.github.io/) provides a minimalist
VMM, allowing the creation of lightweight virtual machines, called microVMs,
that are faster and more resource-efficient than traditional VMs. In contrast
with [QEMU](https://www.qemu.org/),
[Firecracker](https://firecracker-microvm.github.io/) aims to provide a smaller
set of devices for the VMs. The main benefit of Firecracker comes from its fast
VM instantiation and guest OS boot.

#### Installing Firecracker

[Firecracker](https://firecracker-microvm.github.io/) is not available through
a package manager, but it can easily be installed. The [Getting
Started](https://github.com/firecracker-microvm/firecracker/blob/main/docs/getting-started.md) guide
of [Firecracker](https://firecracker-microvm.github.io/) describes how users
can set up [Firecracker](https://firecracker-microvm.github.io/). Long story short,
we can fetch a
[Firecracker](https://firecracker-microvm.github.io/) binary with the following
commands:

```bash
ARCH="$(uname -m)"
VERSION="v[[ versions.firecracker ]]"
release_url="https://github.com/firecracker-microvm/firecracker/releases"
ARCHIVE="firecracker-${VERSION}-${ARCH}.tgz"
curl -fsSL ${release_url}/download/${VERSION}/${ARCHIVE} -o ${ARCHIVE}
# Verify the archive, and rename the binary to "firecracker"
curl -fsSL ${release_url}/download/${VERSION}/${ARCHIVE}.sha256.txt | sha256sum -c && \
  tar --no-same-owner -xzf ${ARCHIVE} && \
  sudo install -m 755 release-${VERSION}-${ARCH}/firecracker-${VERSION}-${ARCH} /usr/local/bin/firecracker
rm -fr release-${VERSION}-${ARCH} ${ARCHIVE}
```

It is important to note that `urunc` expects to find the `firecracker` binary
located in the `$PATH` and named `firecracker`.

!!! note

    We use the v[[ versions.firecracker ]] version of
    [Firecracker](https://firecracker-microvm.github.io/), due to some [booting
    issues](https://github.com/unikraft/unikraft/issues/1410) of Unikraft in newer
    versions. However, FreeBSD requires version 1.12 or newer.

#### Firecracker and `urunc`

In the case of [Firecracker](https://firecracker-microvm.github.io/), `urunc`
makes use of its `virtio-net` device to provide network support for the
guest through a tap device. In addition, `urunc` can leverage
[Firecracker](https://firecracker-microvm.github.io/)'s initrd option in order
to provide the guest with an initial RamFS (initramfs).
[Firecracker](https://firecracker-microvm.github.io/) does not support
shared-fs between the host and the guest. However, it does provide support for
virtio-block.

`urunc` supports both options, depending on the guest. The
initramfs can be used with Unikraft and Linux, and virtio-block with Linux and
FreeBSD.

Supported guests with `urunc`:

- [Unikraft](unikernel-support.md#unikraft)
- [Linux](unikernel-support.md#linux)
- [FreeBSD](unikernel-support.md#freebsd)

An example unikernel:

```bash
sudo nerdctl run --rm -ti --runtime io.containerd.urunc.v2 \
    harbor.nbfc.io/nubificus/urunc/nginx-firecracker-unikraft-initrd:latest
```

### Cloud Hypervisor

[Cloud Hypervisor](https://www.cloudhypervisor.org/) is an open-source virtual
machine monitor that runs on top of the KVM hypervisor. It is based on the
rust-vmm project and works in a similar way to Firecracker. Cloud Hypervisor
provides a modern, secure, and efficient virtual machine monitor with a focus on
cloud workloads. It supports virtio devices and offers fast boot times with
minimal overhead.

#### Installing Cloud Hypervisor

Cloud Hypervisor can be installed by downloading a pre-built binary from the
[releases page](https://github.com/cloud-hypervisor/cloud-hypervisor/releases).
The commands read its SHA-256 checksum from the GitHub API with `jq`:

/// tab | x86_64

```bash
VERSION="v[[ versions.clh ]]"
release_url="https://api.github.com/repos/cloud-hypervisor/cloud-hypervisor/releases/tags/${VERSION}"
ASSET=$(wget -qO- "${release_url}" | jq -c --arg name "cloud-hypervisor-static" '.assets[] | select(.name == $name)')
DIGEST=$(echo "${ASSET}" | jq -r .digest)
wget -qO cloud-hypervisor "$(echo "${ASSET}" | jq -r .browser_download_url)"
echo "${DIGEST#sha256:}  cloud-hypervisor" | sha256sum -c && \
  sudo install -m 755 cloud-hypervisor /usr/local/bin/cloud-hypervisor
rm cloud-hypervisor
```

///

/// tab | aarch64

```bash
VERSION="v[[ versions.clh ]]"
release_url="https://api.github.com/repos/cloud-hypervisor/cloud-hypervisor/releases/tags/${VERSION}"
ASSET=$(wget -qO- "${release_url}" | jq -c --arg name "cloud-hypervisor-static-aarch64" '.assets[] | select(.name == $name)')
DIGEST=$(echo "${ASSET}" | jq -r .digest)
wget -qO cloud-hypervisor "$(echo "${ASSET}" | jq -r .browser_download_url)"
echo "${DIGEST#sha256:}  cloud-hypervisor" | sha256sum -c && \
  sudo install -m 755 cloud-hypervisor /usr/local/bin/cloud-hypervisor
rm cloud-hypervisor
```

///

#### Cloud Hypervisor and `urunc`

In the case of [Cloud Hypervisor](https://www.cloudhypervisor.org/), `urunc`
makes use of its `virtio-net` device to provide network support for the
guest through a tap device. `urunc` can also leverage Cloud Hypervisor's
initramfs option to provide the guest with an initial RamFS. Cloud
Hypervisor supports virtio-block for storage and virtiofs for shared
filesystems between the host and guest.

Supported guests with `urunc`:

- [Linux](unikernel-support.md#linux)

An example guest:

```bash
sudo nerdctl run --rm -ti --runtime io.containerd.urunc.v2 \
    ghcr.io/urunc-dev/guest-images/nginx-linux-cloud-hypervisor-raw:latest
```

### Solo5-hvt

[Solo5-hvt](https://github.com/Solo5/solo5) is a lightweight, high-performance
virtual machine monitor designed to run unikernels in a virtualized environment.
As a part of the broader Solo5 project,
[Solo5-hvt](https://github.com/Solo5/solo5) provides a minimal, efficient
abstraction layer for running unikernels on modern hardware, leveraging hardware
virtualization technologies. Some of the key benefits of
[Solo5-hvt](https://github.com/Solo5/solo5) are its simplicity and extremely
fast boot times of unikernels. In contrast to the other virtual machine
monitors, [Solo5-hvt](https://github.com/Solo5/solo5) does not provide support
for virtIO devices. Instead, it defines its own interface, which can be used for
network and block I/O.

#### Installing Solo5-hvt

Solo5 can be installed by building from source. However, in order to do that,
we will need a few packages.

```bash
sudo apt install libseccomp-dev pkg-config build-essential
```

Next, we can clone and build `solo5-hvt`.

```bash
git clone -b v[[ versions.solo5 ]] https://github.com/Solo5/solo5.git
cd solo5
./configure.sh && make -j$(nproc)
sudo cp tenders/hvt/solo5-hvt /usr/local/bin
```

It is important to note that `urunc` expects to find the `solo5-hvt` binary
located in the `$PATH` and named as `solo5-hvt`. Otherwise its full path must be
specified in the `path` field of [`urunc`'s
configuration](configuration.md#monitor-fields).

The `solo5-hvt` built this way is dynamically linked, so its shared libraries
need to be listed in the `host_libs` field of [`urunc`'s
configuration](configuration.md#monitor-fields).

#### Solo5-hvt and `urunc`

In the case of [Solo5-hvt](https://github.com/Solo5/solo5), `urunc` supports
all the devices and utilizes a tap device to provide network in the unikernel.
For the storage part, `urunc` supports the block storage interface of
[Solo5-hvt](https://github.com/Solo5/solo5), which can be used in two ways,
either with a block image inside the container image, or using the devmapper as
a snapshotter.

In the first case, we copy inside the container image a block image that
contains all the data we want to pass in the unikernel.

In the second case, we copy directly all the files we want the unikernel to
access inside the container's image. Using devmapper `urunc` will use the
container's image snapshot as a block image for the unikernel. It is important
to note that the unikernel framework must support the respective filesystem
type (e.g. ext2/3/4). This is the case for Rumprun unikernels, which support
ext2.

Supported unikernel frameworks with `urunc`:

- [Rumprun](unikernel-support.md#rumprun)
- [MirageOS](unikernel-support.md#mirage)

An example unikernel with a block image inside the container's rootfs:

```bash
sudo nerdctl run --rm -ti --runtime io.containerd.urunc.v2 \
    harbor.nbfc.io/nubificus/urunc/redis-hvt-rumprun-block:latest
```

### Hyperlight

[Hyperlight](https://github.com/hyperlight-dev/hyperlight) is an open-source,
lightweight Virtual Machine Monitor (VMM) designed to be embedded directly
within applications, rather than run as a standalone process. It is a [Cloud
Native Computing Foundation](https://cncf.io/) sandbox project and creates
microVMs with a minimal device model and no in-VM kernel of its own, which
allows it to reach very low instantiation latencies. Specifically in the case
of Unikraft, there is
[hyperlight-unikraft](https://github.com/hyperlight-dev/hyperlight-unikraft),
which makes Hyperlight a host-level VMM, able to boot Unikraft unikernels. In
contrast with [QEMU](https://www.qemu.org/) and
[Firecracker](https://firecracker-microvm.github.io/), Hyperlight does not
provide any VirtIO devices. Both network and file I/O cross the VM boundary as
typed host function calls, rather than through paravirtual devices.

#### Installing Hyperlight

The host binary that `urunc` invokes is `hluk`, the CLI of the
[hyperlight-unikraft](https://github.com/hyperlight-dev/hyperlight-unikraft)
project. It embeds the Unikraft kernel it boots, so there is nothing else to
install. The release provides a prebuilt, statically linked `hluk` for
x86_64 and aarch64 Linux:

```bash
ARCH="$(uname -m)"
VERSION="v[[ versions["hyperlight-unikraft"] ]]"
release_url="https://github.com/hyperlight-dev/hyperlight-unikraft/releases"
ARCHIVE="hluk-${VERSION}-${ARCH}-unknown-linux-musl.tar.gz"
curl -fsSL ${release_url}/download/${VERSION}/${ARCHIVE} -o ${ARCHIVE}
curl -fsSL ${release_url}/download/${VERSION}/SHA256SUMS | grep " ${ARCHIVE}\$" | sha256sum -c && \
  tar --no-same-owner -xzf ${ARCHIVE}
rm -f ${ARCHIVE}
```

We recommend this static (musl) build of `hluk` for use with `urunc`.

Alternatively, `hluk` can be installed from
[crates.io](https://crates.io/crates/hyperlight-unikraft) with
`cargo install hyperlight-unikraft`, or built from source with
`cargo build --release` at the root of the repository, which pins the
[Rust](https://rustup.rs/) toolchain it requires.

It is important to note that `urunc` expects to find the `hluk` binary located
in the `$PATH` and named `hluk`. Otherwise, the path should be declared in the
[urunc configuration](configuration.md#monitor-configuration). Therefore, to
install it:

```bash
sudo install -m0755 hluk /usr/local/bin/hluk
```

On Kubernetes, [`urunc-deploy`](tutorials/How-to-urunc-on-k8s.md#urunc-deploy)
ships `hluk` and, with `hluk` in its `HYPERVISORS` list as it is by default,
installs it on every node under `/opt/urunc/bin` and points the configuration
it writes at it, so there is nothing to install by hand.

#### Hyperlight and `urunc`

In the case of [Hyperlight](https://github.com/hyperlight-dev/hyperlight),
`urunc` boots the guest with `hluk run`. The `initrd` annotation keeps the
same meaning as with the rest of the supported monitors: it is the rootfs CPIO
that `hluk` maps into the guest as its initial RamFS (initramfs). The `binary`
annotation, on the other hand, is optional for this monitor, since `hluk`
embeds the Unikraft kernel it boots. When an image sets it, `urunc` passes the
file to `hluk` as the kernel to boot instead (its `--kernel` option). Both
files are tied to the installed `hluk` version: a kernel has to match its host
ABI and the runtime driver inside the rootfs speaks the protocol of that
version, so the images that
[hyperlight-unikraft](https://github.com/hyperlight-dev/hyperlight-unikraft)
publishes for a release are the ones to build on for that release.

An image can also carry a saved `hluk` snapshot instead of a kernel and an
initrd, through the `com.urunc.unikernel.snapshot` annotation. It names a
directory inside the image, written by `hluk snapshot save`, which `urunc`
hands to `hluk snapshot run`, so the guest resumes from the saved state, with
its runtime already initialized, instead of booting. A snapshot stands in for
both the `binary` and the `initrd` annotations and cannot be combined with
them. It is tied to the exact `hluk` release that saved it.

The command line of the container is passed to `hluk` through its
`--guest-exec` option. It names a file inside the initrd along with its
arguments, which the runtime driver of the guest executes. An empty command
line leaves the guest to its conventional entrypoint (`/entrypoint.py`,
`/entrypoint` etc.). The environment variables of the container are set in the
guest (`--env`).

A memory limit of the container becomes the scratch memory of the guest
(`--scratch-mb`). Without a limit, `urunc` does not apply the
`default_memory_mb` of the monitor, as it does for the rest of the monitors, and
leaves the size to `hluk`, which gives each guest runtime the memory it is
tested with (e.g. 256 MiB for Python, 1536 MiB for the agent image).

[Hyperlight](https://github.com/hyperlight-dev/hyperlight) does not provide any
VirtIO devices, nor a tap-based network interface. Instead, `hluk` forwards the
socket calls of the guest to real sockets that it opens itself. Since `hluk`
runs inside the network namespace of the container, the guest uses that
namespace as it is: the address of the pod, its routes, and any
NetworkPolicy that applies to it. For that reason, `urunc` does not create a
tap device for this monitor, nor does it redirect the traffic of the
container's interface or give the monitor `CAP_NET_ADMIN` and `/dev/net/tun`,
and it starts `hluk` with networking enabled, both
outbound (`--net`) and inbound (`--port=all`). The network namespace remains the
boundary, as for any other container. A container started with no network has
no interface in its namespace, and `urunc` then leaves the guest to the default
of `hluk`, which is no network at all. A deployment can also limit the ports
the guest may serve on, as a second boundary inside the namespace, with the
`com.urunc.unikernel.hyperlightPorts` annotation; without it the guest serves
on any port, as a container does. The `resolv.conf` of the container is
mounted into the monitor and installed in the guest as well (`--resolv-conf`),
both when it boots and when it resumes from a snapshot, so that cluster names
resolve inside the guest. The guest binds ports as the user of the container:
a container that runs as a non-root user needs
`net.ipv4.ip_unprivileged_port_start=0` in its network namespace to serve on a
port below 1024 (Docker sets it; on Kubernetes, set the sysctl in the pod),
since the monitor keeps no capability across the switch to that user.

For the time being, initramfs is the only supported storage option. Neither
virtio-block nor devmapper-backed block storage can be used. Upstream `hluk`
can also preopen host directories for the guest and forward POSIX file
operations to them. We plan to add support for this option.

Rootfs images for every guest runtime that `hluk` supports (Python, Node.js,
.NET, Go, Rust, C, Bash and more) are published under
`ghcr.io/hyperlight-dev/hyperlight-unikraft`, and the `demos/urunc` directory
of the [hyperlight-unikraft](https://github.com/hyperlight-dev/hyperlight-unikraft)
repository shows how to package one of them, along with its annotations, as an
OCI image for `urunc`.

Supported unikernel frameworks with `urunc`:

- [Unikraft](unikernel-support.md#unikraft)

An example unikernel:

```bash
sudo nerdctl run --rm -ti --runtime io.containerd.urunc.v2 docker.io/urunc/hello-hyperlight-unikraft:v[[ versions["hyperlight-unikraft"] ]]
```

### hvi

[hvi](https://github.com/brig-sh/hvi-vmm) is a minimal, lightweight KVM-based
microVMM designed for running Linux guests with minimal footprint and strong
isolation. Distributed as a single Rust executable for x86-64 and aarch64, `hvi`
provides a simple device model where all devices reside on `virtio-mmio` and the
VMM enforces its own internal seccomp sandbox filters.

#### Installing hvi

Building a statically linked binary is recommended for ease of use
(dynamically linked binaries require additional `host_libs` configuration):

```bash
git clone https://github.com/brig-sh/hvi-vmm.git
cd hvi-vmm
rustup target add x86_64-unknown-linux-musl
cargo build --release --target x86_64-unknown-linux-musl
sudo install -m0755 target/x86_64-unknown-linux-musl/release/hvi /usr/local/bin/hvi
```

`urunc` expects the `hvi` binary to be available in `$PATH` or configured via
`monitors.hvi.path`.

#### hvi and `urunc`

`urunc` integrates with `hvi` to perform direct Linux kernel boot (without
firmware or a bootloader), supporting both compressed and uncompressed kernel
images, using `virtio-mmio` devices for block storage and networking, as well as
vhost-user virtiofs for shared filesystem support. By default, `urunc` runs
`hvi` with its internal seccomp sandbox enabled, or disables it with
`--no-sandbox` when container seccomp is unconfined.

Supported guests with `urunc`:

- [Linux](unikernel-support.md#linux)

An example guest:

```bash
sudo nerdctl run --rm -ti --runtime io.containerd.urunc.v2 ghcr.io/urunc-dev/guest-images/nginx-linux-hvi-raw:latest
```

## Software-based isolation monitors

Except for the traditional VM-based isolation solutions, there are other
solutions which provide isolation using software-based technologies too. In
that case the monitor interacts with a user-space kernel on top of which the
application is running. The user-space kernel intercepts or defines a set of
system calls and then forwards them to the monitor. To further strengthen
security, it is common to use seccomp filters to limit the exposure of the host
OS to the monitor.

A well-known example of such a technology is [gVisor](https://gvisor.dev/).
Unfortunately, gVisor does not support the execution of any unikernel
framework.

### Solo5-spt

In a similar way,
[Solo5-spt](https://github.com/Solo5/solo5) is a specialized backend for the
Solo5 project, designed to run unikernels in systems that do not have access to
hardware-assisted virtualization technologies.
[Solo5-spt](https://github.com/Solo5/solo5) executes a unikernel monitor with a
seccomp filter allowing only seven system calls. The unikernel running on top of Solo5-spt
interacts with this monitor through a similar interface with
[Solo5-hvt](https://github.com/Solo5/solo5), facilitating network and block
storage I/O. [Solo5-spt](https://github.com/Solo5/solo5) can provide extremely
fast instantiation times, very small overhead, along with performant execution.

#### Installing Solo5-spt

The installation process of [Solo5-spt](https://github.com/Solo5/solo5) is
similar to the [Solo5-hvt](https://github.com/Solo5/solo5) one. In fact, both
projects share the same repository. Hence we can follow the same steps as in
Solo5-hvt. At first, make sure to install the necessary packages.

```bash
sudo apt install libseccomp-dev pkg-config build-essential
```

Next, we can clone and build `solo5-spt`.

```bash
git clone -b v[[ versions.solo5 ]] https://github.com/Solo5/solo5.git
cd solo5
./configure.sh && make -j$(nproc)
sudo cp tenders/spt/solo5-spt /usr/local/bin
```

It is important to note that `urunc` expects to find the `solo5-spt` binary
located in the `$PATH` and named `solo5-spt`. Otherwise its full path must be
specified in the `path` field of [`urunc`'s
configuration](configuration.md#monitor-fields).

The `solo5-spt` built this way is dynamically linked, so its shared libraries
need to be listed in the `host_libs` field of [`urunc`'s
configuration](configuration.md#monitor-fields).

#### Solo5-spt and `urunc`

Similarly with [Solo5-hvt](https://github.com/Solo5/solo5), `urunc` supports
all the devices of [Solo5-spt](https://github.com/Solo5/solo5). For more
information take a look at the respective [Solo5-hvt
section](#solo5-hvt-and-urunc).

Supported unikernel frameworks with `urunc`:

- [Rumprun](unikernel-support.md#rumprun)
- [MirageOS](unikernel-support.md#mirage)

An example unikernel which utilizes devmapper for block storage:

```bash
sudo nerdctl run --rm -ti --snapshotter devmapper --runtime io.containerd.urunc.v2 \
    harbor.nbfc.io/nubificus/urunc/redis-spt-rumprun-raw:latest
```
