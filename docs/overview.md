# urunc: A Lightweight Container Runtime for Unikernels

The main goal of `urunc` is to bridge the gap between traditional unikernels and
containerized environments, enabling seamless integration with cloud-native
architectures. Designed to fully leverage the container semantics and benefits
from the OCI tools and methodology, `urunc` aims to become
"runc for unikernels", while offering compatibility with the Container
Runtime Interface (CRI). Unikernels are packaged inside OCI-compatible images
and `urunc` launches the unikernel on top of the underlying Virtual Machine or
seccomp monitors. Thus, developers and administrators can package, deliver,
deploy and manage unikernels using familiar cloud-native practices.

To this end, `urunc` acts like any other OCI runtime. The main difference
between `urunc` and other container runtimes is that, instead of spawning a
simple process, it uses a Virtual Machine Monitor (VMM) or a sandbox monitor to
run the unikernel. It is important to note that `urunc` does not
require any particular software running alongside the user's application inside
or outside the unikernel. As a result, `urunc` is able to support any unikernel
framework or similar technologies, while maintaining as low overhead as
possible.

## Key features

- **OCI Compatibility**: Compatible with the Open Container Initiative (OCI) standards, enabling the use of existing container tools and workflows.
- **Container Runtime Interface (CRI) Support**: Compatible with Kubernetes and other CRI-based systems for seamless integration into container orchestration platforms.
- **Unikernel Support**: Run applications and user code as unikernels, unlocking the performance and security advantages of unikernel technology.
- **Integration with VMMs and other strong sandboxing mechanisms**: Use lightweight VMMs or sandbox monitors to launch unikernels, facilitating efficient resource isolation and management.
- **Un-opinionated and Extensible**: Straightforward and easy integration of new unikernel frameworks and sandboxing mechanisms without any porting overhead.

## Use cases

Unikernels are well known as a good fit for a variety of use cases, such as:

- **Microservices**: The lightweight and almost diminished *OS noise* of unikernels
  can significantly improve the execution of applications, making unikernels an
  attractive fit for microservices.
- **Serverless and FaaS**: The extremely fast instantiation time of unikernels
  satisfies the event-driven, short-lived and scalable characteristics of
  serverless computing.
- **Edge computing**: The lightweight notion of unikernels suits edge devices very well,
  where resource constraints and performance are critical.
- **Sensitive environments**: The inherited strong VM-based isolation, along with
  the minimized attack surface of unikernels, provides strong security guarantees
  for sensitive applications, which demand high security standards.

In all the above use cases, `urunc` facilitates the seamless integration of
unikernels with existing cloud-native tools and technologies, enabling the effortless
distribution and management of applications running as unikernels.

## Current support of unikernels and VM/Sandbox monitors

The following table provides an overview of the currently supported VMMs and
Sandbox monitors, along with the unikernels that can run on top of them.

| Unikernel | VM/Sandbox Monitor | Arch | Storage |
|-----------|--------------------|------|---------|
| [Rumprun](unikernel-support.md#rumprun) | [Solo5-hvt](hypervisor-support.md#solo5-hvt), [Solo5-spt](hypervisor-support.md#solo5-spt) | x86, aarch64 | Block/Devmapper |
| [Unikraft](unikernel-support.md#unikraft) | [Qemu](hypervisor-support.md#qemu), [Firecracker](hypervisor-support.md#aws-firecracker), [Hyperlight](hypervisor-support.md#hyperlight) | x86 | Initrd, 9pfs (Qemu) |
| [MirageOS](unikernel-support.md#mirage) | [Qemu](hypervisor-support.md#qemu), [Solo5-hvt](hypervisor-support.md#solo5-hvt), [Solo5-spt](hypervisor-support.md#solo5-spt) | x86, aarch64 | Block (Solo5) |
| [Mewz](unikernel-support.md#mewz) | [Qemu](hypervisor-support.md#qemu) | x86 | In-memory |
| [Linux](unikernel-support.md#linux) | [Qemu](hypervisor-support.md#qemu), [Firecracker](hypervisor-support.md#aws-firecracker), [Cloud-Hypervisor](hypervisor-support.md#cloud-hypervisor) | x86, aarch64 | Initrd, Block/Devmapper, 9pfs (Qemu), Virtiofs (Qemu, Cloud-Hypervisor) |
| [Hermit](unikernel-support.md#hermit) | [Qemu](hypervisor-support.md#qemu) | x86 | Initrd |
| [FreeBSD](unikernel-support.md#freebsd) | [Firecracker](hypervisor-support.md#aws-firecracker), [Qemu](hypervisor-support.md#qemu) | x86 | Block/Devmapper, 9pfs (Qemu) |

## Adopters

See [ADOPTERS.md](https://github.com/urunc-dev/urunc/blob/main/ADOPTERS.md) for
organizations using `urunc`. If you use `urunc`, please consider adding
yourself to the list.

## Community and Meetings

Join us for our monthly open meetings, held every last Wednesday of the month.
These sessions are a great opportunity to share ideas, ask questions, and stay
connected with the project team and other contributors.

- Meeting frequency: Monthly (last Wednesday of the month)
- Time: 15:00 UTC
- Format: Open agenda + roadmap review ([Minutes & Agenda](https://docs.google.com/document/d/1hyFtbIqN__O4epiot-avn5LPDXwOsAX_qAQc2cjhgTE))
- Platform: [LF meetings](https://zoom-lfx.platform.linuxfoundation.org/meeting/91431746302?password=92a8b698-8d9d-43d3-9037-450804362208)
- Invitation: [link](https://zoom-lfx.platform.linuxfoundation.org/meeting/91431746302?password=92a8b698-8d9d-43d3-9037-450804362208&invite=true)
- [Slack channel](https://cloud-native.slack.com/archives/C08V201G35J)

## Quick links

- [urunc Slack channel](https://cloud-native.slack.com/archives/C08V201G35J)
- [Contributing](developer-guide/contribute.md)
- [Getting metrics from `urunc`](developer-guide/timestamps.md)
- [Integration with k8s](tutorials/How-to-urunc-on-k8s.md)
