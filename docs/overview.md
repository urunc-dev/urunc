# What is urunc?

`urunc` is an OCI container runtime that runs every container as a lightweight
virtual machine, or inside a software-based sandbox. The guest is a unikernel or
a minimal Linux or FreeBSD system, which is packaged as a typical OCI image.
Therefore, developers and administrators can package, deliver, deploy and manage
such workloads using familiar cloud-native practices.

The main goal of `urunc` is to bridge the gap between unikernels and
containerized environments and to become "runc for unikernels".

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
  Linux or FreeBSD kernel with the rootfs of the application. We say
  *unikernel* only when the guest is one.
- **Sandbox monitor**, or *monitor* for short: the host process that creates
  the sandbox and runs the guest. It is a virtual machine monitor, such as
  QEMU, Firecracker, Cloud Hypervisor, Hyperlight or Solo5-hvt, or a
  software-based one, such as Solo5-spt. The sandbox monitor is the process of
  the container.
- **Sandbox**: the boundary between the guest and the host. It is a VM, or a
  process that the monitor restricts to a few system calls with seccomp.
- **Container**: a container as Docker, nerdctl and Kubernetes see it. With
  `urunc`, every container is a sandbox monitor that runs a guest.

## Why urunc

### The VM is the container

`urunc` sets up the environment of the container and then executes the sandbox
monitor in it. The monitor becomes the
process of the container. `urunc` does not stay around and it does not require
any agent inside the guest. The only extra process is `virtiofsd`, when the
rootfs of the guest is shared through virtiofs.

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
container, through the annotations of its image, and different combinations can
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
  default contains no host libraries.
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
host, such as Kata Containers, gVisor and Hyperlight. They take different
approaches, they can run side by side in the same cluster, and some of them
share building blocks. The [similar projects](similar-projects.md) page
describes each one and how it relates to `urunc`.

## When not to use urunc

`urunc` is not a drop-in replacement of `runc` for every workload. In particular:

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

## Use cases

Unikernels and minimal VMs are a good fit for a variety of use cases, such as:

- **Sandboxing**: The strong VM-based isolation, along with the minimized
  attack surface of unikernels, suits untrusted, multi-tenant or sensitive
  applications, such as [AI agents](tutorials/ai-agent.md).
- **CI/CD**: Every build or test job can run in a throwaway VM, while the job
  remains a container image in the existing pipelines and registries.
- **Serverless and FaaS**: The fast instantiation of unikernels satisfies the
  event-driven, short-lived and scalable nature of serverless computing.
  `urunc` works with [Knative Serving](tutorials/knative.md).
- **Edge and low-resource devices**: Small guests fit the resource constraints
  of edge devices. In a [small
  experiment](https://nubificus.co.uk/blog/runtime_benchmarking_rpi/), a
  Raspberry Pi 5 with 8 GB of RAM ran up to 430 pods with `urunc`.
- **Microservices**: The almost diminished *OS noise* of unikernels can improve
  the execution of applications, making them an attractive fit for
  microservices.

In all the above use cases, `urunc` facilitates the seamless integration of
guests with existing cloud-native tools and technologies, enabling the
effortless distribution and management of applications running in guests.

## Next steps

- [Get started](getting-started/index.md) with Docker, containerd or Kubernetes.
- Learn [how `urunc` works](design/index.md).
- [Build and package](package/index.md) an image.
