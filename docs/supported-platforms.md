# Supported platforms

`urunc` is available on GNU/Linux for x86_64 and aarch64.

## Guests and monitors

The following table shows the unikernels and other guests that can run on top of
each VMM or sandbox monitor.

<div class="table-matrix" markdown>

| Guest | [QEMU](hypervisor-support.md#qemu) | [Firecracker](hypervisor-support.md#aws-firecracker) | [Cloud Hypervisor](hypervisor-support.md#cloud-hypervisor) | [Hyperlight](hypervisor-support.md#hyperlight) | [Solo5-hvt](hypervisor-support.md#solo5-hvt) | [Solo5-spt](hypervisor-support.md#solo5-spt) |
|-------|:---:|:---:|:---:|:---:|:---:|:---:|
| [Rumprun](unikernel-support.md#rumprun) |  |  |  |  | :material-check-circle:{ .yes title="Supported" } | :material-check-circle:{ .yes title="Supported" } |
| [Unikraft](unikernel-support.md#unikraft) | :material-check-circle:{ .yes title="Supported" } | :material-check-circle:{ .yes title="Supported" } |  | :material-check-circle:{ .yes title="Supported" } |  |  |
| [MirageOS](unikernel-support.md#mirage) | :material-check-circle:{ .yes title="Supported" } |  |  |  | :material-check-circle:{ .yes title="Supported" } | :material-check-circle:{ .yes title="Supported" } |
| [Mewz](unikernel-support.md#mewz) | :material-check-circle:{ .yes title="Supported" } |  |  |  |  |  |
| [Linux](unikernel-support.md#linux) | :material-check-circle:{ .yes title="Supported" } | :material-check-circle:{ .yes title="Supported" } | :material-check-circle:{ .yes title="Supported" } |  |  |  |
| [Hermit](unikernel-support.md#hermit) | :material-check-circle:{ .yes title="Supported" } |  |  |  |  |  |
| [FreeBSD](unikernel-support.md#freebsd) | :material-check-circle:{ .yes title="Supported" } | :material-check-circle:{ .yes title="Supported" } |  |  |  |  |

</div>

## Architectures and storage

The architecture and the storage options depend on the guest. Some of the storage
options are available only over specific monitors, as noted in the table.

| Guest | Architecture | Storage |
|-------|--------------|---------|
| [Rumprun](unikernel-support.md#rumprun) | x86,&nbsp;aarch64 | Block/devmapper |
| [Unikraft](unikernel-support.md#unikraft) | x86 | Initrd, 9pfs (QEMU) |
| [MirageOS](unikernel-support.md#mirage) | x86,&nbsp;aarch64 | Block (Solo5) |
| [Mewz](unikernel-support.md#mewz) | x86 | In-memory |
| [Linux](unikernel-support.md#linux) | x86,&nbsp;aarch64 | Initrd, Block/devmapper, 9pfs (QEMU), Virtiofs (QEMU, Cloud Hypervisor) |
| [Hermit](unikernel-support.md#hermit) | x86 | Initrd |
| [FreeBSD](unikernel-support.md#freebsd) | x86 | Block/devmapper, 9pfs (QEMU) |

## More information

For more information, please check the pages about:

- [Monitors](hypervisor-support.md): the VMMs and the sandbox monitors, along
  with their installation.
- [Unikernels and other guests](unikernel-support.md): the supported guests and
  how `urunc` runs them.
- [Sample images](Sample-images.md): ready-to-run images for every guest.

We plan to add support for more unikernel frameworks and other platforms too.
Feel free to [contact us](community.md) for a specific unikernel framework or
similar technologies that you would like to see in `urunc`.
