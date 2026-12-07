---
layout: default
title: "Storage"
description: "Storage handling in urunc"
---

# Storage in Urunc

## Overview

When a container uses a block-based root filesystem (see the
[design overview](index.md)), `urunc` inspects the container's bind mounts for
volumes formatted with a filesystem supported by the target unikernel (such as
an `ext2` image file). Instead of exposing these volumes through host
filesystem mounts, `urunc` passes the underlying block device directly to the
sandbox so the unikernel can mount it inside the guest.

On Linux, when the host container runtime or operator mounts an image file on
the host, it creates a loop device (`/dev/loopX`). Because the host and guest
cannot safely keep the same filesystem mounted in parallel, and because the
VMM or sandbox monitor runs inside its own isolated root filesystem (the
monitor rootfs), `urunc` unmounts the volume on the host during setup and
replicates the block device node into the monitor rootfs.

## Loop-backed volumes and `autoclear`

User-space tools such as `mount` and `losetup` typically set the
[`LO_FLAGS_AUTOCLEAR`](https://www.kernel.org/doc/Documentation/ABI/testing/sysfs-block-loop)
flag on loop devices created for file-backed mounts. With `autoclear` enabled,
the kernel destroys the loop device as soon as its last open reference closes.
If `urunc` unmounts the host filesystem while `LO_FLAGS_AUTOCLEAR` is set, the
kernel tears down the loop device before the sandbox can attach it.

To keep the loop device available for the sandbox and still let the host clean
it up later, `urunc` toggles `LO_FLAGS_AUTOCLEAR` across the container
lifecycle (implemented in `pkg/unikontainers/block.go`):

### Setup

During container creation, `urunc` inspects each bind mount source via
`/proc/thread-self/mountinfo`. If the filesystem type is supported by the
unikernel, `urunc` checks `/sys/class/block/<dev>/loop` to see whether the
source is a loop device. When `LO_FLAGS_AUTOCLEAR` is enabled, `urunc` clears
the flag with `IoctlLoopSetStatus64`, records that it changed `autoclear` in
the container's saved monitor resources, and unmounts the host mountpoint. The
loop device then persists on the host while `urunc` creates the device node
inside the monitor rootfs. If device-node setup fails before container setup
completes, `urunc` immediately rolls back by remounting the volume and restoring
`LO_FLAGS_AUTOCLEAR`.

### Teardown

During container `delete`, `urunc` loads the saved monitor resources and
restores any bind-mounted block volumes in best-effort mode. If the original
host mountpoint is not already mounted, `urunc` remounts the block device at
that path using the saved filesystem type and VFS mount options. If `urunc`
cleared `LO_FLAGS_AUTOCLEAR` during setup, it sets `LO_FLAGS_AUTOCLEAR` back on
the loop device so the kernel destroys the device when the host runtime tears
down the mount.

## Orphaned loop devices when `delete` is skipped

`urunc` restores the host mount and re-enables `LO_FLAGS_AUTOCLEAR` only in the
`delete` path (or during setup rollback if device-node creation fails). If
`delete` is never called, for example when a container is stopped without being
deleted or when the container runtime crashes, the loop device remains attached
on the host with `autoclear` disabled and its host mountpoint unrestored. The
same can happen if setup fails partway through multiple volumes after an
earlier volume was unmounted, or if `delete` encounters a best-effort restore
error before finishing all volumes.

Orphaned loop devices continue holding references to their backing image
files, consume loop device slots, and can cause `EBUSY` or mount conflicts on
subsequent runs.

## Manual cleanup

The commands below require `root` (`sudo`) privileges and `losetup` / `findmnt`
(from `util-linux`).

1. Remove any stopped containers first using your container runtime (or
   `urunc delete`) so `urunc` can restore mounts normally and no stale container
   state keeps a reference to `/dev/loopX`. Detaching a loop device manually
   while an unremoved `urunc` container still references it can cause a later
   `urunc delete` to mount a reassigned loop device.

2. List attached loop devices and their backing files:

   ```bash
   sudo losetup -a
   sudo losetup -l
   ```

   Look at the `BACK-FILE` and `AUTOCLEAR` columns in `losetup -l`
   (`AUTOCLEAR` is `0` when disabled). Note that `AUTOCLEAR=0` also appears for
   currently running `urunc` containers and unrelated host loop devices (such
   as snap packages), so match the backing file path to the abandoned
   container before proceeding.

3. Confirm that the target device (replace `/dev/loopX` with the device from the
   previous step) is neither mounted on the host (`sudo findmnt /dev/loopX`
   returns no output and exits non-zero) nor in use by an active container or
   sandbox process (`urunc list` and checking active monitor/VMM processes).

4. Detach the orphaned loop device:

   ```bash
   sudo losetup -d /dev/loopX
   ```

Detaching the loop device releases the kernel loop mapping without modifying
the backing image file.
