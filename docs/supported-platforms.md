# Supported platforms

`urunc` is available on GNU/Linux for x86_64 and aarch64. The following table
provides an overview of the currently supported VMMs and sandbox monitors, along
with the unikernels and other guests that can run on top of them.

| Unikernel | VM/Sandbox Monitor | Arch | Storage |
|-----------|--------------------|------|---------|
| [Rumprun](unikernel-support.md#rumprun) | [Solo5-hvt](hypervisor-support.md#solo5-hvt), [Solo5-spt](hypervisor-support.md#solo5-spt) | x86, aarch64 | Block/Devmapper |
| [Unikraft](unikernel-support.md#unikraft) | [Qemu](hypervisor-support.md#qemu), [Firecracker](hypervisor-support.md#aws-firecracker), [Hyperlight](hypervisor-support.md#hyperlight) | x86 | Initrd, 9pfs (Qemu) |
| [MirageOS](unikernel-support.md#mirage) | [Qemu](hypervisor-support.md#qemu), [Solo5-hvt](hypervisor-support.md#solo5-hvt), [Solo5-spt](hypervisor-support.md#solo5-spt) | x86, aarch64 | Block (Solo5) |
| [Mewz](unikernel-support.md#mewz) | [Qemu](hypervisor-support.md#qemu) | x86 | In-memory |
| [Linux](unikernel-support.md#linux) | [Qemu](hypervisor-support.md#qemu), [Firecracker](hypervisor-support.md#aws-firecracker), [Cloud-Hypervisor](hypervisor-support.md#cloud-hypervisor) | x86, aarch64 | Initrd, Block/Devmapper, 9pfs (Qemu), Virtiofs (Qemu, Cloud-Hypervisor) |
| [Hermit](unikernel-support.md#hermit) | [Qemu](hypervisor-support.md#qemu) | x86 | Initrd |
| [FreeBSD](unikernel-support.md#freebsd) | [Firecracker](hypervisor-support.md#aws-firecracker), [Qemu](hypervisor-support.md#qemu) | x86 | Block/Devmapper, 9pfs (Qemu) |

For more information, please check the pages about:

- [Monitors](hypervisor-support.md): the VMMs and the sandbox monitors, along
  with their installation.
- [Unikernels and other guests](unikernel-support.md): the supported guests and
  how `urunc` runs them.
- [Sample images](Sample-images.md): ready-to-run images for every guest.

We plan to add support for more unikernel frameworks and other platforms too.
Feel free to [contact us](community.md) for a specific unikernel framework or
similar technologies that you would like to see in `urunc`.
