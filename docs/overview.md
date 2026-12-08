# What is urunc?

`urunc` is an OCI container runtime that runs every container as a lightweight
virtual machine, or inside a software-based sandbox. The guest is a unikernel or
a minimal Linux or BSD system, which is packaged as a typical OCI image.
Therefore, developers and administrators can package, distribute, deploy and
manage such workloads using familiar cloud-native practices.

<figure markdown>
[![A client runs a container with Docker, nerdctl or Kubernetes. On the host, containerd pulls the image from a registry and starts the urunc shim, which invokes urunc. For every container, urunc executes a monitor with the guest and the application. The pause container of a pod and the other containers that are not for urunc are handed over to runc.](assets/images/urunc-overview-light.svg#only-light){ width="736" height="482" loading="lazy" }](assets/images/urunc-overview-light.svg){ .only-wide }
[![A client runs a container with Docker, nerdctl or Kubernetes. On the host, containerd pulls the image from a registry and starts the urunc shim, which invokes urunc. For every container, urunc executes a monitor with the guest and the application. The pause container of a pod and the other containers that are not for urunc are handed over to runc.](assets/images/urunc-overview-dark.svg#only-dark){ width="736" height="482" loading="lazy" }](assets/images/urunc-overview-dark.svg){ .only-wide }
[![A client runs a container with Docker, nerdctl or Kubernetes. On the host, containerd pulls the image from a registry and starts the urunc shim, which invokes urunc. For every container, urunc executes a monitor with the guest and the application. The pause container of a pod and the other containers that are not for urunc are handed over to runc.](assets/images/urunc-overview-narrow-light.svg#only-light){ width="360" height="682" loading="lazy" }](assets/images/urunc-overview-narrow-light.svg){ .only-narrow }
[![A client runs a container with Docker, nerdctl or Kubernetes. On the host, containerd pulls the image from a registry and starts the urunc shim, which invokes urunc. For every container, urunc executes a monitor with the guest and the application. The pause container of a pod and the other containers that are not for urunc are handed over to runc.](assets/images/urunc-overview-narrow-dark.svg#only-dark){ width="360" height="682" loading="lazy" }](assets/images/urunc-overview-narrow-dark.svg){ .only-narrow }
</figure>

## Terminology

The documentation uses the following terms:

- **Guest**: the software that boots inside the sandbox together with the
  application. It is a unikernel, such as Unikraft, MirageOS or Rumprun, or a
  general-purpose kernel, such as Linux or BSD, with the rootfs of the
  application. We use the term *unikernel* only when the guest is one.
- **Sandbox monitor**, or *monitor* for short: the host process that creates
  the sandbox and runs the guest. It is a virtual machine monitor, such as
  QEMU, Firecracker, Cloud Hypervisor, Hyperlight or Solo5-hvt, or a
  software-based one, such as Solo5-spt. The sandbox monitor is the process of
  the container.
- **Sandbox**: the boundary between the guest and the host. It is a VM, or a
  process whose access to the host kernel the monitor restricts, by using a
  user-space kernel and by delegating only specific operations (e.g. I/O) to the
  host kernel through a minimal interface.
- **Container**: a container as Docker, nerdctl and Kubernetes see it. With
  `urunc`, every container is a sandbox monitor that runs a guest.

## Why urunc

### The sandbox is the container

`urunc` sets up the environment of the container and then executes the sandbox
monitor in it. The monitor becomes the process of the container. `urunc` does
not stay around and it does not require any agent inside the guest or alongside
the monitor. The only extra process is `virtiofsd`, when the rootfs of the
guest is shared through virtiofs.

### The same tools and workflows

`urunc` acts like any other OCI runtime. We can use it with Docker, nerdctl,
`ctr` and `crictl`, all of which are part of `urunc`'s end-to-end tests. In
Kubernetes, we select it for a pod with a [RuntimeClass](tutorials/How-to-urunc-on-k8s.md)
and it also supports [Knative](tutorials/knative.md) services. The images are
OCI images and can be stored in any registry.

The containers that are not packaged for `urunc`, such as the pause container
and the sidecars of a pod, are handed over to `runc`. As a result, both kinds of
containers can live in the same pod.

<figure markdown>
[![In a pod with the urunc runtime class, the container of the workload runs inside a guest, a VM or a sandbox, and its process on the host is the monitor. The sidecars and the pause container of the pod are plain containers on the kernel of the host. The kubelet asks containerd through CRI, containerd starts the urunc shim and the shim invokes urunc for every container. urunc executes the monitor for the workload and hands the other containers over to runc.](assets/images/urunc-pod-light.svg#only-light){ width="736" height="612" loading="lazy" }](assets/images/urunc-pod-light.svg){ .only-wide }
[![In a pod with the urunc runtime class, the container of the workload runs inside a guest, a VM or a sandbox, and its process on the host is the monitor. The sidecars and the pause container of the pod are plain containers on the kernel of the host. The kubelet asks containerd through CRI, containerd starts the urunc shim and the shim invokes urunc for every container. urunc executes the monitor for the workload and hands the other containers over to runc.](assets/images/urunc-pod-dark.svg#only-dark){ width="736" height="612" loading="lazy" }](assets/images/urunc-pod-dark.svg){ .only-wide }
[![In a pod with the urunc runtime class, the container of the workload runs inside a guest, a VM or a sandbox, and its process on the host is the monitor. The sidecars and the pause container of the pod are plain containers on the kernel of the host. The kubelet asks containerd through CRI, containerd starts the urunc shim and the shim invokes urunc for every container. urunc executes the monitor for the workload and hands the other containers over to runc.](assets/images/urunc-pod-narrow-light.svg#only-light){ width="360" height="666" loading="lazy" }](assets/images/urunc-pod-narrow-light.svg){ .only-narrow }
[![In a pod with the urunc runtime class, the container of the workload runs inside a guest, a VM or a sandbox, and its process on the host is the monitor. The sidecars and the pause container of the pod are plain containers on the kernel of the host. The kubelet asks containerd through CRI, containerd starts the urunc shim and the shim invokes urunc for every container. urunc executes the monitor for the workload and hands the other containers over to runc.](assets/images/urunc-pod-narrow-dark.svg#only-dark){ width="360" height="666" loading="lazy" }](assets/images/urunc-pod-narrow-dark.svg){ .only-narrow }
<figcaption>A pod with the urunc runtime class: the workload in a guest, the sidecars next to it</figcaption>
</figure>

### The guest and the monitor that fit the application

`urunc` is not tied to a specific guest or monitor. The choice is made per
container, through runtime or image annotations, and different combinations can
run side by side on the same node. The available combinations are listed in the
[supported platforms](supported-platforms.md).

### Existing containers, without changes to the application

Besides unikernels, `urunc` can boot the rootfs of an existing container image on
top of a minimal Linux kernel. For instance, the following Containerfile is
enough for [bunny](https://github.com/nubificus/bunny) to produce an image of
Redis for `urunc`:

```Dockerfile title="Containerfile"
#syntax=harbor.nbfc.io/nubificus/bunny:latest
FROM redis:alpine
```

For more information, please check the [tutorial about existing
containers](tutorials/existing-container-linux.md).

### A confined monitor

A guest needs to escape to the monitor before it reaches the host. For that
reason, `urunc` also confines the monitor:

- It runs in the namespaces of the container, with a dedicated rootfs, which by
  default contains only the monitor binary.
- It runs as the [user of the container](tutorials/Non-root-monitor-execution.md)
  and not necessarily as root.
- It uses the [seccomp filters](design/seccomp.md) of the monitors that provide
  them.

### The container's snapshot as the rootfs of the guest

With a block-based snapshotter, such as devmapper, `urunc` attaches the snapshot
of the container directly to the guest, if the guest supports its filesystem.
Otherwise, it can share the rootfs of the container through virtiofs or 9pfs. An
initrd or a block image inside the container image can be used too.

### Hardware virtualization is optional

On hosts without KVM, the [Solo5-spt](hypervisor-support.md#solo5-spt) monitor
runs MirageOS and Rumprun unikernels as processes that are restricted to a few
system calls with seccomp.

## Similar projects { #how-it-compares }

`urunc` is one of several open source projects that isolate containers from the
host, such as Kata Containers and gVisor. They take different approaches, they
can run side by side in the same cluster, and some of them share building
blocks. The [similar projects](similar-projects.md) page describes each one and
how it relates to `urunc`.

## When not to use urunc

`urunc` is not a drop-in replacement for other container runtimes for every
workload. In particular:

- `urunc` does not implement the `exec` command. Therefore, `docker exec` and
  `kubectl exec` do not work for its containers.
- [Host networking](design/index.md#networking) is not supported.
- Every `urunc` container is a separate VM or sandbox. Hence, the containers of a
  pod do not share the same guest.
- Not every guest supports all monitors, architectures and storage options.
  Please check the [supported platforms](supported-platforms.md) first.
- Existing containers over Linux need a kernel inside the image and we strongly
  recommend an [init process](tutorials/existing-container-linux.md), which
  becomes part of the guest.
- We strongly recommend using `urunc` with containerd or CRI-O and not as a
  standalone OCI container runtime.

## Use cases

`urunc` fits workloads that need a strong boundary from the host, but still
have to start and scale like containers. For example:

- **AI agents and untrusted code**: Each agent, tenant or piece of untrusted
  code runs in a sandbox of its own, with its own kernel, and is managed like
  any other container. The tutorials show how to [sandbox an AI
  agent](tutorials/ai-agent.md) and how to use `urunc` as the runtime of [Agent
  Sandbox](tutorials/agent-sandbox.md).
- **Serverless and FaaS**: Short-lived functions start in lightweight
  sandboxes, with a boot time close to that of a plain container. `urunc` works
  with [Knative Serving](tutorials/knative.md).
- **CI/CD**: Every build or test job can run in a throwaway sandbox, while the
  job remains a container image in the existing pipelines and registries.
- **Edge and small devices**: Small guests fit the limited resources of edge
  devices. A Raspberry Pi 5 with 8 GB of RAM [ran up to 430
  pods](benchmarks.md#density-on-a-raspberry-pi) with `urunc`.
- **BSD workloads on Linux**: [FreeBSD
  applications](tutorials/freebsd-workloads.md) run as OCI containers on Linux
  hosts, next to Linux containers.
- **Microservices**: The low *OS noise* of unikernels can improve the
  performance of a microservice.

In all of these cases, the workloads stay OCI images, and Docker, containerd
and Kubernetes manage them like any other container.

## Next steps

- [Get started](getting-started/index.md) with Docker, containerd or Kubernetes.
- Learn [how `urunc` works](design/index.md).
- [Build and package](package/index.md) an image.
