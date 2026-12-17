# How it works

This section describes the high-level architecture of `urunc`, along with the
design choices and limitations.

## Overview

`urunc` is a container runtime designed to bridge the gap between traditional
unikernels and containerized environments. It enables seamless integration with
cloud-native architectures by leveraging familiar OCI (Open Container
Initiative) tools and methodologies. By acting as a unikernel container runtime
compatible with the Container Runtime Interface (CRI), `urunc` allows unikernels
to be managed like containers, opening up possibilities for lightweight,
secure, and high-performance application deployment.

In `urunc`, the user code runs inside a guest on top of a sandbox monitor. As
a result, `urunc` guarantees strong
isolation among the containers and inherits the enhanced security features of
unikernels, such as their small attack surface.

In the unikernel context a single-process application runs directly on top of a
Virtual Machine (VM) or a sandbox. At the same time, in the VM context, every
VM runs as a process. `urunc` combines these two characteristics
and treats the VM's process, which executes the guest that runs the
application, as the container's process. This way, `urunc` does not require any
auxiliary process running alongside the guest, maintaining as little overhead
as possible. Instead `urunc` directly manages the application running in the
guest through the sandbox monitor. Moreover, `urunc` does not
require any modifications in the unikernel framework and hence all unikernel
frameworks and similar technologies can easily integrate with `urunc`.

<figure markdown>
[![With Docker, the docker CLI talks to dockerd, which uses containerd. nerdctl talks to containerd directly. In Kubernetes, the kubelet asks containerd through CRI to start a pod with the urunc runtime class. In all cases, containerd starts containerd-shim-urunc-v2, which invokes urunc. urunc executes the monitor that boots the guest, and hands the pause container and other containers that are not for urunc over to runc.](../assets/images/urunc-stack-light.svg#only-light){ width="736" height="606" loading="lazy" }](../assets/images/urunc-stack-light.svg){ .only-wide }
[![With Docker, the docker CLI talks to dockerd, which uses containerd. nerdctl talks to containerd directly. In Kubernetes, the kubelet asks containerd through CRI to start a pod with the urunc runtime class. In all cases, containerd starts containerd-shim-urunc-v2, which invokes urunc. urunc executes the monitor that boots the guest, and hands the pause container and other containers that are not for urunc over to runc.](../assets/images/urunc-stack-dark.svg#only-dark){ width="736" height="606" loading="lazy" }](../assets/images/urunc-stack-dark.svg){ .only-wide }
[![With Docker, the docker CLI talks to dockerd, which uses containerd. nerdctl talks to containerd directly. In Kubernetes, the kubelet asks containerd through CRI to start a pod with the urunc runtime class. In all cases, containerd starts containerd-shim-urunc-v2, which invokes urunc. urunc executes the monitor that boots the guest, and hands the pause container and other containers that are not for urunc over to runc.](../assets/images/urunc-stack-narrow-light.svg#only-light){ width="360" height="630" loading="lazy" }](../assets/images/urunc-stack-narrow-light.svg){ .only-narrow }
[![With Docker, the docker CLI talks to dockerd, which uses containerd. nerdctl talks to containerd directly. In Kubernetes, the kubelet asks containerd through CRI to start a pod with the urunc runtime class. In all cases, containerd starts containerd-shim-urunc-v2, which invokes urunc. urunc executes the monitor that boots the guest, and hands the pause container and other containers that are not for urunc over to runc.](../assets/images/urunc-stack-narrow-dark.svg#only-dark){ width="360" height="630" loading="lazy" }](../assets/images/urunc-stack-narrow-dark.svg){ .only-narrow }
</figure>

## Execution flow

The process of starting a new container with `urunc` starts at the
high-level runtime (`containerd`):

- `containerd` unpacks the image into a supported snapshotter (e.g. `devmapper`)
  and invokes `urunc`, like any other OCI runtime.
- `urunc` parses the image's rootfs and annotations, initiating the required
  setup procedures. In particular, it creates the container's state file.
- Subsequently, `urunc` sets up the stdio and spawns a new process inside the
  container's namespaces. Then, it stores the PID of that process and invokes
  the `createRuntime` and `createContainer` hooks (if any).
- When `containerd` starts the container, `urunc` configures any required
  resources such as block devices or network interfaces and runs the
  `startContainer` hooks.
- Depending on the specified unikernel type and annotations, `urunc` selects the
  appropriate VMM or sandbox monitor (e.g. QEMU, Solo5-spt) and boots the
  unikernel. The unikernel runs inside its own isolated environment, interacting
  with external systems through the namespaces and devices configured by
  `urunc`.
- Finally, `urunc` invokes the `poststart` hooks and the guest is up and
  running as a container. We can manage its lifecycle like any other container
  through `urunc` (e.g. stopping, restarting, or deleting the container).

## The container

The following figure shows the components of a `urunc` container:

<figure markdown>
[![urunc runs the monitor inside the namespaces of the container, with a dedicated rootfs that contains the monitor binary, the devices that it needs and the rootfs of the container. The traffic of the network interface of the container is redirected with tc to a tap device of the guest. The snapshot of the container reaches the guest as a block device, through virtiofs or 9pfs, or the guest uses an initrd from the image.](../assets/images/urunc-architecture-light.svg#only-light){ width="736" height="600" loading="lazy" }](../assets/images/urunc-architecture-light.svg){ .only-wide }
[![urunc runs the monitor inside the namespaces of the container, with a dedicated rootfs that contains the monitor binary, the devices that it needs and the rootfs of the container. The traffic of the network interface of the container is redirected with tc to a tap device of the guest. The snapshot of the container reaches the guest as a block device, through virtiofs or 9pfs, or the guest uses an initrd from the image.](../assets/images/urunc-architecture-dark.svg#only-dark){ width="736" height="600" loading="lazy" }](../assets/images/urunc-architecture-dark.svg){ .only-wide }
[![urunc runs the monitor inside the namespaces of the container, with a dedicated rootfs that contains the monitor binary, the devices that it needs and the rootfs of the container. The traffic of the network interface of the container is redirected with tc to a tap device of the guest. The snapshot of the container reaches the guest as a block device, through virtiofs or 9pfs, or the guest uses an initrd from the image.](../assets/images/urunc-architecture-narrow-light.svg#only-light){ width="360" height="808" loading="lazy" }](../assets/images/urunc-architecture-narrow-light.svg){ .only-narrow }
[![urunc runs the monitor inside the namespaces of the container, with a dedicated rootfs that contains the monitor binary, the devices that it needs and the rootfs of the container. The traffic of the network interface of the container is redirected with tc to a tap device of the guest. The snapshot of the container reaches the guest as a block device, through virtiofs or 9pfs, or the guest uses an initrd from the image.](../assets/images/urunc-architecture-narrow-dark.svg#only-dark){ width="360" height="808" loading="lazy" }](../assets/images/urunc-architecture-narrow-dark.svg){ .only-narrow }
</figure>

## Networking

`urunc` expects every container to run in a separate network namespace from
the host's. At start, it creates a tap device in that namespace and gives the
sandbox a private address on it (`172.16.1.2/30`). The container keeps its own
address, and the traffic between the two goes through NAT:

- the connections of the sandbox leave with the address of the container,
- a new connection to the address of the container goes to the sandbox, unless
  another container of the pod listens on its port, as in a pod without a
  sandbox,
- the replies to the connections of the other containers of the pod stay with
  them.

The application in the sandbox therefore sees `172.16.1.2` as its address, and
reaches the other containers of the pod at `172.16.1.1`. If the NAT rules
cannot be added, for example because `iptables` is not available, the sandbox
gets the address of the container and all its traffic, and the other
containers of the pod lose their network while it runs.

Host networking is therefore not supported: `nerdctl run --net=host`,
`docker run --network host`, and Kubernetes pods with `hostNetwork: true`
will not work with `urunc` and might break the network of the host.

## Native and libcontainer modes

`urunc` can prepare the execution environment of the monitor in two ways, which
we select with the `libcontainer` field of the [`[runtime]`
section](../configuration.md#runtime) in the configuration.

In the native mode (`libcontainer = false`), `urunc create` re-executes itself
inside the namespaces of the container. When `urunc start` runs, this process
sets up the rootfs of the monitor, the devices and the network, and then
executes the monitor.

In the libcontainer mode (`libcontainer = true`), `urunc create` describes the
execution environment of the monitor (namespaces, cgroups, mounts and
capabilities) and creates it with the libcontainer library of `runc`. The init
process of libcontainer waits until `urunc start`, then executes `urunc
monitor`, an internal command that creates the tap device and executes the
monitor. In this mode:

- vAccel is not supported.
- Only the timestamps of `urunc create` and `urunc start` are
  [gathered](../developer-guide/timestamps.md).
- `urunc` itself runs inside the execution environment of the monitor. Hence, a
  dynamically linked `urunc` needs its libraries listed in `host_libs`.
- `virtiofsd` needs the `--sandbox none` option.

## Image format and annotations

To support guests in a containerized environment, `urunc` requires specific
metadata embedded in OCI container images. These images must include the
guest binary, configuration and any other files required by the application
or the guest and the aforementioned metadata which dictate how the guest
should be run. The metadata can be passed to `urunc` either in the form of
[annotations](https://github.com/opencontainers/runtime-spec/blob/main/config.md#annotations)
or as a specific file in the container's rootfs. For a detailed explanation and
an up-to-date list of the currently supported annotations, take a look at the
[packaging unikernels page](../package/index.md#annotations).

Although `urunc`-formatted guest images are not designed to be executed by
other container runtimes, they can still be stored and distributed via generic
container registries, such as Docker Hub or Harbor. This ensures compatibility
with standard cloud-native workflows for building, shipping, and deploying
applications.
