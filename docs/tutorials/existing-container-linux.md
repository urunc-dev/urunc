# Running existing containers over Linux

While Linux is not a unikernel framework, it remains the most widely used kernel
in cloud infrastructure. As a result, the majority of applications and services
are built to run on Linux. At the same time, Linux has a highly
configurable build system, and as proven by
[Lupine](https://dl.acm.org/doi/10.1145/3342195.3387526), we can build tailored
Linux kernels optimized for running a single application.

With this goal in mind, this guide walks through the steps required to take an
existing container image and execute it on top of `urunc` as a Linux virtual
machine (VM).

Overall, we need to do the following:

1. Build or reuse a Linux kernel.
2. (Optional but recommended) Build or fetch an init process.
3. Prepare the final image by appending the Linux kernel (and init) and setting up
   the `urunc` annotations.

<figure markdown>
[![A terminal that builds an image for urunc from redis:alpine with bunny, runs it with Docker and pings it](../assets/images/urunc-linux.gif){ loading=lazy width=1120 height=600 }](../assets/images/urunc-linux.gif)
<figcaption>An existing Redis image over a Linux kernel and QEMU, with bunny</figcaption>
</figure>

???+ example "The commands of the recording"

    ```bash
    cat Containerfile
    docker build -q -f Containerfile -t redis-urunc .
    docker run -d --name redis --runtime io.containerd.urunc.v2 redis-urunc
    docker inspect redis | grep IPAddress
    redis-cli -h 172.17.0.2 ping
    ps -C qemu-system-x86_64 -o pid,comm
    ```

## Linux kernel

The main requirement for running existing containers on top of `urunc` is a
Linux kernel. `urunc` does not need much from it. However, Linux runs on top of
a virtual machine monitor, such as [QEMU](https://qemu.org),
[Firecracker](https://github.com/firecracker-microvm/firecracker) or
[Cloud Hypervisor](https://www.cloudhypervisor.org/), so the kernel needs the
drivers of the devices that the monitor provides (e.g. virtio devices).

### Prebuilt kernels

The [guest-images](https://github.com/urunc-dev/guest-images) repository
builds Linux kernels from the latest longterm (LTS) release and publishes them
as signed container images, with the kernel at `/.boot/kernel`:

- `ghcr.io/urunc-dev/guest-images/linux-kernel:generic`, the uncompressed
  kernel (`vmlinux` on x86)
- `ghcr.io/urunc-dev/guest-images/linux-kernel:generic-compressed`, the
  compressed kernel (`bzImage` on x86)

The `generic` kernel is a general-purpose guest, with cgroups, namespaces,
overlayfs and netfilter. Each image also carries the expanded `.config`, and
its labels name the kernel.org tarball and the defconfig it was built from.

[bunny](https://github.com/nubificus/bunny) uses the following images by
default, again with the kernel at `/.boot/kernel`:

- `harbor.nbfc.io/nubificus/bunny/linux-kernel-qemu:latest`
- `harbor.nbfc.io/nubificus/bunny/linux-kernel-firecracker:latest`
- `harbor.nbfc.io/nubificus/bunny/linux-kernel-cloud-hypervisor:latest`

### Building a minimal kernel

For a smaller kernel, we can start from `tinyconfig` and add only what `urunc`
needs from the guest: PVH boot, a serial console, virtio devices over PCI and
MMIO, networking from the `ip=` boot parameter, and an ext4, 9p or virtiofs
root filesystem. It also leaves out the virtual terminal and the PS/2 keyboard
and mouse, since probing for them delays the boot. The following fragment does that for x86_64:

??? example "urunc.config"

    ```text
    # A minimal x86_64 guest for urunc, on top of `make tinyconfig`.

    # Boot: 64-bit, PVH entry for Firecracker, Cloud Hypervisor and Qemu
    CONFIG_64BIT=y
    CONFIG_SMP=y
    CONFIG_NR_CPUS=64
    CONFIG_HYPERVISOR_GUEST=y
    CONFIG_PARAVIRT=y
    CONFIG_KVM_GUEST=y
    CONFIG_PVH=y
    CONFIG_ACPI=y
    CONFIG_PCI=y
    CONFIG_PCI_MSI=y

    # Console on ttyS0, with only warnings and errors by default
    CONFIG_PRINTK=y
    CONFIG_PRINTK_TIME=y
    CONFIG_CONSOLE_LOGLEVEL_DEFAULT=4
    CONFIG_TTY=y
    CONFIG_SERIAL_8250=y
    CONFIG_SERIAL_8250_CONSOLE=y

    # What applications and urunit expect from the kernel
    CONFIG_MULTIUSER=y
    CONFIG_BINFMT_ELF=y
    CONFIG_BINFMT_SCRIPT=y
    CONFIG_FUTEX=y
    CONFIG_EPOLL=y
    CONFIG_SIGNALFD=y
    CONFIG_TIMERFD=y
    CONFIG_EVENTFD=y
    CONFIG_SHMEM=y
    CONFIG_AIO=y
    CONFIG_FILE_LOCKING=y
    CONFIG_INOTIFY_USER=y
    CONFIG_POSIX_TIMERS=y
    CONFIG_BLK_DEV_INITRD=y
    CONFIG_PROC_FS=y
    CONFIG_SYSFS=y
    CONFIG_TMPFS=y
    CONFIG_DEVTMPFS=y
    CONFIG_DEVTMPFS_MOUNT=y

    # Virtio devices, over PCI (Qemu, Cloud Hypervisor) and MMIO (Firecracker)
    CONFIG_VIRTIO_MENU=y
    CONFIG_VIRTIO_PCI=y
    CONFIG_VIRTIO_MMIO=y
    CONFIG_VIRTIO_MMIO_CMDLINE_DEVICES=y
    CONFIG_BLOCK=y
    CONFIG_BLK_DEV=y
    CONFIG_VIRTIO_BLK=y
    CONFIG_NETDEVICES=y
    CONFIG_NET_CORE=y
    CONFIG_VIRTIO_NET=y

    # Networking, configured from the ip= boot parameter
    CONFIG_NET=y
    CONFIG_UNIX=y
    CONFIG_INET=y
    CONFIG_IP_PNP=y
    CONFIG_IPV6=y

    # Root filesystems: block (ext4), 9p and virtiofs
    CONFIG_EXT4_FS=y
    CONFIG_NET_9P=y
    CONFIG_NET_9P_VIRTIO=y
    CONFIG_9P_FS=y
    CONFIG_9P_FS_POSIX_ACL=y
    CONFIG_FUSE_FS=y
    CONFIG_VIRTIO_FS=y

    # No virtual terminal and no PS/2 keyboard and mouse: probing for the mouse
    # delays the boot by about 400 ms
    # CONFIG_VT is not set
    # CONFIG_ACPI_BUTTON is not set
    # CONFIG_INPUT is not set
    # CONFIG_SERIO is not set
    ```

Save it as `urunc.config` and build the kernel from the latest LTS release:

```bash
sudo apt install build-essential flex bison bc libelf-dev
curl -LO https://cdn.kernel.org/pub/linux/kernel/v6.x/linux-6.18.66.tar.xz
tar -xf linux-6.18.66.tar.xz
cp urunc.config linux-6.18.66/kernel/configs/
cd linux-6.18.66
make tinyconfig urunc.config
make -j$(nproc) vmlinux
```

The resulting `vmlinux` is about 15 MiB, while the `generic` one is about
23 MiB, and it boots on QEMU, Firecracker and Cloud Hypervisor. The
configuration leaves out cgroups, namespaces, netfilter and other features
that the application might need. In that case, add the respective options to
the fragment and build again.

## Init process

After booting, the Linux kernel hands control to the init process, the first
user-space program. This process acts as the root of the process tree and must
remain running. If it exits, the kernel will panic.

In single-application environments, the application itself can serve as init.
However, this is not always reliable:

- If the application exits, the system halts.
- CLI argument handling may be incorrect: Linux does not natively support
  multi-word arguments via kernel boot parameters. Each space-separated word is
  treated as a separate argument.
- A few necessary operations (such as mounting `/proc` and setting the default
  route) might be required before executing the application.
- The Linux kernel can only handle a limited number of characters in its boot
  parameters. If too many or very long environment variables are passed, the
  boot process will fail once that limit is exceeded.

For all the above reasons, we strongly recommend using a dedicated init process.
We provide [urunit](https://github.com/nubificus/urunit), a lightweight init
designed specifically for `urunc`. It performs the following actions:

1. Sets the default route through `eth0`, if the gateway is in a different subnet
   than the IP of the container. This is often the case when we deploy
   the container in a Kubernetes cluster and the Linux kernel would fail to set
   the gateway.
2. Reads the application command and its arguments from the configuration.
3. Mounts `/proc`, `/sys` and a tmpfs on `/tmp`.
4. Reads and sets the environment variables for the application execution.
5. Reads and sets the uid, gid and working directory for the application execution.
6. Mounts the block volumes of the container.
7. Acts as a reaper, cleaning up zombie processes.
8. Terminates the application and shuts the guest down, when the monitor sends a
   shutdown event (see [Graceful shutdown](#graceful-shutdown)).

To pass the necessary information to
[urunit](https://github.com/nubificus/urunit), `urunc` uses a configuration
file that it passes to the VM with the following format:

```text title="Configuration of urunit"
UES
/* list of environment variables */
UEE
UCS
UID:<uid>
GID:<gid>
WD:<working_dir>
ARC:<number of arguments>
ARV:<argument> /* one line per argument */
UCE
UBS
ID:<serial id of the block device> /* one ID and MP pair per block volume */
MP:<mountpoint>
UBE
```

In order to minimize the dependencies for the Linux kernel running as guest,
`urunc` attaches this configuration file as an initrd of the VM and sets the
`retain_initrd` kernel boot parameter. In that way,
[urunit](https://github.com/nubificus/urunit) will be able to read the
configuration file from `/sys/firmware/initrd`. In case the guest is configured
to boot with a user-specified initrd, then `urunc` will archive in the cpio
format the configuration file and concatenate it with the user-provided initrd.
The Linux kernel can handle concatenated initrds and hence the
configuration file will appear in the guest's rootfs.

As a result, in case [urunit](https://github.com/nubificus/urunit) is used we
strongly recommend configuring the Linux kernel with the following
configuration options:

- Support for initrd `CONFIG_BLK_DEV_INITRD`
- Support for sysfs `CONFIG_SYSFS`
- Support for procfs `CONFIG_PROC_FS`

You can obtain [urunit](https://github.com/nubificus/urunit) in two ways:

- Via the container image: `harbor.nbfc.io/nubificus/urunit:latest`,
  with the binary located at `/urunit`.
- Build a static binary from [urunit's
  repository](https://github.com/nubificus/urunit#building).

!!! warning

    The binaries in [urunit's release
    page](https://github.com/nubificus/urunit/releases) (v0.1.0) do not read the
    configuration file and hence they cannot start the application with the
    current version of `urunc`.

### Graceful shutdown

If the monitor has a control socket, `urunc` can stop a container gracefully. To
enable this, set
[`socket_path`](../configuration.md#graceful-shutdown) for the monitor:

```toml title="/etc/urunc/config.toml"
[monitors.qemu]
socket_path = "/tmp/qmp.sock"
```

When we stop the container, [urunit](https://github.com/nubificus/urunit)
receives the shutdown event of the monitor and sends `SIGTERM` to the application
and to every other process in the guest. If any of them is still running after 5
seconds, [urunit](https://github.com/nubificus/urunit) sends `SIGKILL`. In the
end, it unmounts the block volumes and shuts the guest down. Without
`socket_path`, the monitor exits immediately and the application gets no signal.

The Linux kernel needs the drivers that deliver the event:

- QEMU and Cloud Hypervisor on x86_64: `CONFIG_INPUT_EVDEV` and
  `CONFIG_ACPI_BUTTON`.
- QEMU on aarch64: `CONFIG_INPUT_EVDEV`, `CONFIG_GPIO_PL061` and
  `CONFIG_KEYBOARD_GPIO`.
- Firecracker on x86_64: `CONFIG_VT` and `CONFIG_KEYBOARD_ATKBD`. Firecracker on
  aarch64 has no shutdown event.

[urunit](https://github.com/nubificus/urunit) also needs `CONFIG_SIGNALFD` and,
to find the power button, `CONFIG_DEVTMPFS`.

The [minimal kernel](#building-a-minimal-kernel) of this guide leaves out the
input drivers. For graceful shutdown with QEMU or Cloud Hypervisor on x86_64,
replace `# CONFIG_ACPI_BUTTON is not set` and `# CONFIG_INPUT is not set` in
`urunc.config` with:

```text
CONFIG_INPUT=y
CONFIG_INPUT_EVDEV=y
CONFIG_ACPI_BUTTON=y
# CONFIG_INPUT_KEYBOARD is not set
# CONFIG_INPUT_MOUSE is not set
```

## Preparing the image

To differentiate traditional containers from guests, `urunc` uses specific
[annotations](../package/index.md#annotations). Therefore, to run a container with
a Linux kernel on `urunc`, these annotations must be configured, and the Linux
kernel must be included in the container image's root filesystem. To simplify
this process, we will use [bunny](https://github.com/nubificus/bunny).

Another important aspect is preparing the root filesystem (rootfs). Since we're
booting a full Linux virtual machine, a proper rootfs must be provided. There
are three main ways to do this:

1. Directly using the rootfs of the container's image (requires either a block based snapshotter or 9pfs/Virtiofs).
2. Creating a block image out of a container's image rootfs.
3. Creating an initrd.

### Using directly the container's rootfs

The simplest way to boot an existing container with a Linux kernel on `urunc`
is to reuse the container's rootfs. This is possible either through shared-fs
between the host and the Linux VM or by using devmapper as the snapshotter. In
the latter case containerd's devmapper snapshotter will create a snapshot of
the container's image in the form of a block image and `urunc` can then
directly attach this block image to the VM.

To set up devmapper as a snapshotter please refer to the [installation
guide](../installation.md#setting-and-configuring-devmapper).

#### Preparing the container image

In this case preparing the container image involves two key steps:

1. Append the Linux kernel binary to the container image.
2. Set the appropriate `urunc` annotations.

These tasks can be easily automated with [bunny](https://github.com/nubificus/bunny).

Let's use as an example the `redis:alpine` container image with the Linux
kernel from `harbor.nbfc.io/nubificus/bunny/linux-kernel-qemu:latest`. The
respective `bunnyfile` would look like:

```yaml title="bunnyfile"
#syntax=harbor.nbfc.io/nubificus/bunny:latest
version: v0.1

platforms:
  framework: linux
  monitor: qemu
  architecture: x86

rootfs:
  from: redis:alpine
  type: raw

kernel:
  from: harbor.nbfc.io/nubificus/bunny/linux-kernel-qemu:latest
  path: /.boot/kernel

entrypoint: ["/usr/local/bin/redis-server"]
cmd: ["--port", "6379"]
```

!!! note

    [bunny](https://github.com/nubificus/bunny) keeps the entrypoint and the
    command of the base image, if the `bunnyfile` does not set them. Therefore,
    in order to not use the ones from `redis:alpine`, we set both fields.

We can build the container with:

```bash
docker build -f bunnyfile -t redis/alpine/linux/qemu:latest .
```

Alternatively, if the Linux kernel was built locally, we can update the kernel
section of the bunnyfile to reference the local binary:

```yaml title="bunnyfile"
kernel:
  from: local
  path: vmlinux
```

This setup will run redis-server as the init process. To include
[urunit](https://github.com/nubificus/urunit) in the rootfs, we can use the
`include` field of the `bunnyfile`:

```yaml title="bunnyfile"
rootfs:
  from: redis:alpine
  type: raw
  include:
  - from: harbor.nbfc.io/nubificus/urunit:latest
    source: /urunit
    destination: /urunit
```

Finally, we need to modify the `entrypoint` and `cmd` fields of the `bunnyfile`
to execute [urunit](https://github.com/nubificus/urunit):

```yaml title="bunnyfile"
entrypoint: ["/urunit"]
cmd: ["/usr/local/bin/redis-server"]
```

Alternatively, we can use a Containerfile. In that case,
[bunny](https://github.com/nubificus/bunny) targets Linux on top of QEMU by
default and it adds the Linux kernel,
[urunit](https://github.com/nubificus/urunit) and the `urunc` annotations on its
own. For more information, please check the [bunny
section](../package/index.md#bunny).

```Dockerfile title="Containerfile"
#syntax=harbor.nbfc.io/nubificus/bunny:latest
FROM redis:alpine
```

We can build the container with:

```bash
docker build -f Containerfile -t redis/alpine/linux/qemu:latest .
```

#### Running the container

Unfortunately, Docker requires additional setup to work with the devmapper
snapshotter. Therefore, in order to run the container using Docker, we can
only use shared-fs. Alternatively, if we want to use devmapper as the
snapshotter, we can use [nerdctl](https://github.com/containerd/nerdctl), which
integrates seamlessly with containerd and supports devmapper out of the box.

/// tab | Docker

```bash
docker run --rm -it --runtime "io.containerd.urunc.v2" redis/alpine/linux/qemu:latest
```

Let's find the IP of the container:

```console
$ docker inspect <CONTAINER ID> | grep IPAddress
                    "IPAddress": "172.17.0.2",
```

and we should be able to ping it:

```bash
ping -c 3 172.17.0.2
```

///

/// tab | nerdctl

First, transfer the container image from Docker's image store to containerd:

```bash
docker save redis/alpine/linux/qemu:latest | nerdctl load
```

With the image now available in containerd, we are ready to run the container
using `urunc` and the devmapper snapshotter:

```bash
nerdctl run --rm -it --snapshotter devmapper --runtime "io.containerd.urunc.v2" redis/alpine/linux/qemu:latest
```

Let's find the IP of the container:

```console
$ nerdctl inspect <CONTAINER ID> | grep IPAddress
            "IPAddress": "10.4.0.2",
                    "IPAddress": "10.4.0.2",
                    "IPAddress": "172.16.1.2",
```

and we should be able to ping it:

```bash
ping -c 3 10.4.0.2
```

///

### Using a block image

If we have a block image that can be used as a rootfs, we can instruct `urunc`
to pass this block image as a rootfs.

#### Preparing the container image

To prepare the container image, we first need to create a block image. For
that purpose, we will use the `nginx:alpine` image and we will choose to run it on
top of Firecracker. We can create the block image with the following steps:

```bash
dd if=/dev/zero of=rootfs.ext2 bs=1 count=0 seek=120M
mkfs.ext2 rootfs.ext2
mkdir tmp_mnt
sudo mount rootfs.ext2 tmp_mnt
docker export $(docker create nginx:alpine) -o nginx_alpine.tar
sudo tar -xf nginx_alpine.tar -C tmp_mnt
docker cp $(docker create harbor.nbfc.io/nubificus/urunit:latest):/urunit urunit # If we want urunit as init
sudo install -m 755 urunit tmp_mnt/urunit
sudo umount tmp_mnt
```

Now we have a block image, `rootfs.ext2`, generated from the `nginx:alpine`
container and including the latest [urunit](https://github.com/nubificus/urunit).
We also need a Linux kernel, which we can copy from one of the above images:

```bash
docker cp $(docker create harbor.nbfc.io/nubificus/bunny/linux-kernel-firecracker:latest x):/.boot/kernel vmlinux
```

To package everything together, we will use a file with Containerfile-like syntax,
just to demonstrate how to manually define the required annotations for `urunc`:

```Dockerfile title="Containerfile"
#syntax=harbor.nbfc.io/nubificus/bunny:latest
FROM scratch

COPY vmlinux /kernel
COPY rootfs.ext2 /rootfs.ext2

LABEL "com.urunc.unikernel.binary"="/kernel"
LABEL "com.urunc.unikernel.unikernelType"="linux"
LABEL "com.urunc.unikernel.block"="/rootfs.ext2"
LABEL "com.urunc.unikernel.blkMntPoint"="/"
LABEL "com.urunc.unikernel.hypervisor"="firecracker"
CMD ["/usr/sbin/nginx", "-g", "daemon off;error_log stderr debug;"]
```

[bunny](https://github.com/nubificus/bunny) prepends `/urunit` to the entrypoint
of the container and hence we do not add it in `CMD`. If the block image does not
include [urunit](https://github.com/nubificus/urunit), we need to add
`LABEL "bunny.urunit"="false"`.

We can build the container with:

```bash
docker build -f Containerfile -t nginx/alpine/linux/firecracker:latest .
```

#### Running the container

We can run the container with the following command:

```bash
docker run --rm -it --runtime "io.containerd.urunc.v2" nginx/alpine/linux/firecracker:latest
```

Let's find the IP of the container:

```console
$ docker inspect <CONTAINER ID> | grep IPAddress
                    "IPAddress": "172.17.0.2",
```

and we should be able to curl it:

```bash
curl 172.17.0.2
```

??? example "Expected output"

    ```console
    $ curl 172.17.0.2
    <!DOCTYPE html>
    <html>
    <head>
    <title>Welcome to nginx!</title>
    <style>
    html { color-scheme: light dark; }
    body { width: 35em; margin: 0 auto;
    font-family: Tahoma, Verdana, Arial, sans-serif; }
    </style>
    </head>
    <body>
    <h1>Welcome to nginx!</h1>
    <p>If you see this page, the nginx web server is successfully installed and
    working. Further configuration is required.</p>

    <p>For online documentation and support please refer to
    <a href="http://nginx.org/">nginx.org</a>.<br/>
    Commercial support is available at
    <a href="http://nginx.com/">nginx.com</a>.</p>

    <p><em>Thank you for using nginx.</em></p>
    </body>
    </html>
    ```

### Using initrd as a rootfs

Similarly to the previous approach, we can create an initrd instead of a block
image to use as the root filesystem. To demonstrate this, we will use the
`traefik/whoami` container image as an example.

#### Preparing the container image

First let's create the initrd:

```bash
mkdir tmp_rootfs
docker export $(docker create traefik/whoami) | tar -C tmp_rootfs/ -xvf -
docker cp $(docker create harbor.nbfc.io/nubificus/urunit:latest):/urunit tmp_rootfs/urunit # If we want urunit as init
cd tmp_rootfs
find . | cpio -H newc -o > ../rootfs.initrd
```

Now we have an initrd `rootfs.initrd` generated from `traefik/whoami` and with
[urunit](https://github.com/nubificus/urunit) from its container image. In order
to pack everything together, we can use the following `bunnyfile`:

```yaml title="bunnyfile"
#syntax=harbor.nbfc.io/nubificus/bunny:latest
version: v0.1

platforms:
  framework: linux
  monitor: firecracker
  architecture: x86

rootfs:
  from: local
  type: initrd
  path: rootfs.initrd

kernel:
  from: harbor.nbfc.io/nubificus/bunny/linux-kernel-firecracker:latest
  path: /.boot/kernel

entrypoint: ["/urunit"]
cmd: ["/whoami"]
```

??? example "Creating the initrd with bunny"

    Instead of manually creating the initrd,
    [bunny](https://github.com/nubificus/bunny) can create it from a list of
    files:

    ```yaml title="bunnyfile"
    #syntax=harbor.nbfc.io/nubificus/bunny:latest
    version: v0.1

    platforms:
      framework: linux
      monitor: firecracker
      architecture: x86

    rootfs:
      from: scratch
      type: initrd
      include:
      - from: traefik/whoami
        source: /whoami
        destination: /whoami
      - from: harbor.nbfc.io/nubificus/urunit:latest
        source: /urunit
        destination: /urunit

    kernel:
      from: harbor.nbfc.io/nubificus/bunny/linux-kernel-firecracker:latest
      path: /.boot/kernel

    entrypoint: ["/urunit"]
    cmd: ["/whoami"]
    ```

We can build the container with:

```bash
docker build -f bunnyfile -t traefik/whoami/linux/firecracker:latest .
```

#### Running the container

We can run the container with the following command:

```bash
docker run --rm -it --runtime "io.containerd.urunc.v2" traefik/whoami/linux/firecracker:latest
```

Let's find the IP of the container:

```console
$ docker inspect <CONTAINER ID> | grep IPAddress
                    "IPAddress": "172.17.0.2",
```

and we should be able to curl it:

```console
$ curl 172.17.0.2
Hostname: <CONTAINER ID>
IP: 127.0.0.1
IP: ::1
IP: 172.17.0.2
IP: fe80::1880:1fff:fec8:371e
RemoteAddr: 172.17.0.1:35816
GET / HTTP/1.1
Host: 172.17.0.2
User-Agent: curl/7.81.0
Accept: */*
```
