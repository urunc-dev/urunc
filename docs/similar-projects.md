# Similar projects

`urunc` is one of several open source projects that put a stronger boundary
between a container and the host. Each project takes a different approach and
fits different workloads, so they complement each other.

They also work side by side. Kubernetes selects the container runtime of every
pod through a [RuntimeClass](https://kubernetes.io/docs/concepts/containers/runtime-class/),
so the same cluster can run `runc`, gVisor, Kata Containers and `urunc` at the
same time. Several of these projects share building blocks as well, such as
[QEMU](https://www.qemu.org/), [Firecracker](https://firecracker-microvm.github.io/)
and [Cloud Hypervisor](https://www.cloudhypervisor.org/).

This page summarizes each project from its own documentation and notes how it
relates to `urunc`.

## Kata Containers

[Kata Containers](https://katacontainers.io/) builds lightweight virtual
machines that plug into the container ecosystem, and it is an OpenInfra
Foundation project.

- **How it isolates:** a VM per pod, which can run several containers. The
  guest is a Linux kernel with a guest image, and the `kata-agent` runs inside
  the VM. The containerd shim talks to the agent over ttRPC on a VSOCK socket.
- **Monitors:** QEMU, Cloud Hypervisor and Firecracker, among others.
- **Integration:** a containerd shim v2 runtime, with containerd and CRI-O, and
  RuntimeClass in Kubernetes.

**Relation to `urunc`:** both are containerd shim v2 runtimes, and both can use
QEMU, Firecracker and Cloud Hypervisor. Kata Containers runs a general-purpose
Linux guest with an agent, which suits unmodified containers and pods with
several containers. `urunc` boots one guest per container, the guest comes with
the image, and no agent runs inside it. That suits unikernels and
single-application guests.

For more information, see the [architecture of Kata
Containers](https://github.com/kata-containers/kata-containers/blob/main/docs/design/architecture/README.md).

## gVisor

[gVisor](https://gvisor.dev/) is an application kernel, written in Go, that
implements a Linux-like interface in user space. It is a Cloud Native Computing
Foundation sandbox project.

- **How it isolates:** the Sentry intercepts and serves the system calls of the
  application, without passing them to the host kernel. A Gofer process gives
  the sandbox access to files.
- **Platforms:** systrap, the default, and KVM. Hardware virtualization is
  therefore optional.
- **Integration:** the `runsc` OCI runtime, with Docker and Kubernetes.

**Relation to `urunc`:** both can run without hardware virtualization; `urunc`
does so with the [Solo5-spt](hypervisor-support.md#solo5-spt) monitor. gVisor
runs the existing Linux binaries of a container on its application kernel.
`urunc` runs the guest kernel that ships with the image: a unikernel, or a
Linux or FreeBSD kernel.

For more information, see the [gVisor
documentation](https://gvisor.dev/docs/).

## KubeVirt

[KubeVirt](https://kubevirt.io/) adds virtual machines to Kubernetes, next to
its containers. It is a Cloud Native Computing Foundation project.

- **How it isolates:** a VM per `VirtualMachineInstance`. The VM runs inside a
  pod, where `virt-launcher` starts it through libvirt and QEMU. The guest is
  a full operating system that boots from a disk image.
- **Monitors:** QEMU with KVM.
- **Integration:** custom resources and controllers on top of Kubernetes,
  instead of a container runtime.

**Relation to `urunc`:** KubeVirt manages virtual machines as a workload of
their own, with their disks and their lifecycle. `urunc` is a container
runtime, so the guest ships as an OCI image and runs as a container of a pod.
That suits applications that are packaged as containers, while KubeVirt suits
existing virtual machines.

For more information, see the [architecture of
KubeVirt](https://kubevirt.io/user-guide/architecture/).

## Hyperlight

[Hyperlight](https://hyperlight.org/) is a lightweight Virtual Machine Manager,
designed to be embedded within applications, that runs untrusted code in micro
VMs. It is a Cloud Native Computing Foundation sandbox project.

- **How it isolates:** a microVM per guest, with no guest kernel or operating
  system. Guests are built with the Hyperlight guest library.
- **Hosts:** Linux with KVM or MSHV, and Windows with WHP.

**Relation to `urunc`:** the
[hyperlight-unikraft](https://github.com/hyperlight-dev/hyperlight-unikraft)
project boots Unikraft unikernels on Hyperlight, and `urunc` uses it as one of
its [monitors](hypervisor-support.md#hyperlight). Hence, a Unikraft container
can run on Hyperlight through the same OCI and Kubernetes workflow as any other
`urunc` container.

## Agent Sandbox

[Agent Sandbox](https://agent-sandbox.sigs.k8s.io) is a Kubernetes SIG Apps
project that manages isolated, stateful, singleton workloads, such as AI agent
runtimes. It is a sandbox orchestrator: it provides the `Sandbox` API and
controller, along with templates, claims and warm pools. The isolation itself
comes from the runtime that the RuntimeClass of the pod selects.

**Relation to `urunc`:** `urunc` is one of the runtimes that Agent Sandbox can
use. The [Agent Sandbox tutorial](tutorials/agent-sandbox.md) shows how, based
on the [upstream
example](https://github.com/kubernetes-sigs/agent-sandbox/tree/main/examples/urunc-sandbox).

## At a glance

The following figure and table summarize where the application runs with each
project:

<figure markdown>
[![With runc, the application is a process on the kernel of the host. With gVisor, the application runs on the Sentry, a kernel in user space, next to the Gofer process. Kata Containers runs the containers of a pod and its agent on a Linux kernel in one VM. KubeVirt runs a guest operating system from a disk image in a VM, with QEMU and libvirt in the launcher pod. urunc boots one guest per container, a unikernel or a minimal kernel, and the monitor is the process of the container.](assets/images/urunc-compare-light.svg#only-light){ width="736" height="372" loading="lazy" }](assets/images/urunc-compare-light.svg){ .only-wide }
[![With runc, the application is a process on the kernel of the host. With gVisor, the application runs on the Sentry, a kernel in user space, next to the Gofer process. Kata Containers runs the containers of a pod and its agent on a Linux kernel in one VM. KubeVirt runs a guest operating system from a disk image in a VM, with QEMU and libvirt in the launcher pod. urunc boots one guest per container, a unikernel or a minimal kernel, and the monitor is the process of the container.](assets/images/urunc-compare-dark.svg#only-dark){ width="736" height="372" loading="lazy" }](assets/images/urunc-compare-dark.svg){ .only-wide }
[![With runc, the application is a process on the kernel of the host. With gVisor, the application runs on the Sentry, a kernel in user space, next to the Gofer process. Kata Containers runs the containers of a pod and its agent on a Linux kernel in one VM. KubeVirt runs a guest operating system from a disk image in a VM, with QEMU and libvirt in the launcher pod. urunc boots one guest per container, a unikernel or a minimal kernel, and the monitor is the process of the container.](assets/images/urunc-compare-narrow-light.svg#only-light){ width="360" height="970" loading="lazy" }](assets/images/urunc-compare-narrow-light.svg){ .only-narrow }
[![With runc, the application is a process on the kernel of the host. With gVisor, the application runs on the Sentry, a kernel in user space, next to the Gofer process. Kata Containers runs the containers of a pod and its agent on a Linux kernel in one VM. KubeVirt runs a guest operating system from a disk image in a VM, with QEMU and libvirt in the launcher pod. urunc boots one guest per container, a unikernel or a minimal kernel, and the monitor is the process of the container.](assets/images/urunc-compare-narrow-dark.svg#only-dark){ width="360" height="970" loading="lazy" }](assets/images/urunc-compare-narrow-dark.svg){ .only-narrow }
<figcaption>What runs inside the boundary of each project, and what runs on the host</figcaption>
</figure>

<div class="table-compare" markdown>

| | runc | [gVisor](https://gvisor.dev/docs/architecture_guide/intro/) | [Kata Containers](https://github.com/kata-containers/kata-containers/blob/main/docs/design/architecture/README.md) | urunc |
|---|---|---|---|---|
| The application runs on | the host kernel | an application kernel in user space (Sentry) | a Linux guest kernel | a unikernel, or a Linux or FreeBSD guest kernel |
| Isolation unit | container | sandbox | VM per pod | VM or sandbox per container |
| Component inside the guest | no guest | no guest | `kata-agent` | none required |
| Host processes, besides the shim | the application | Sentry, Gofer | VMM, `virtiofsd` | the monitor (and `virtiofsd` for virtiofs) |

</div>

If something on this page is out of date, please [let us
know](https://github.com/urunc-dev/urunc/issues) or open a pull request.
