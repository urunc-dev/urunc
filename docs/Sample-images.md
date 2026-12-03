# Sample images

In this document, you can find sample images of unikernels and other guests,
most of which are used in `urunc`'s end-to-end tests. This might be helpful for
anyone looking to spawn some example unikernels using `urunc`.

Some of the images need extra options, which are listed along with the image. For
instance:

```bash
sudo nerdctl run --rm -ti --network none --runtime io.containerd.urunc.v2 \
    harbor.nbfc.io/nubificus/urunc/hello-hvt-mirage:latest
```

We are gradually moving to multi-platform images, as well as enriching this
list with new images.

## Linux

The Linux images are multi-platform and are built in the
[guest-images](https://github.com/urunc-dev/guest-images) repository. They are
available under `ghcr.io/urunc-dev/guest-images/`, e.g.
`ghcr.io/urunc-dev/guest-images/nginx-linux-qemu-raw:latest`. The naming
convention used for these images is `$APPLICATION-$GUEST-$MONITOR-$ROOTFS:tag`.

| Image | Architectures | Options |
|-------|---------------|---------|
| `busybox-linux-cloud-hypervisor-raw` | x86_64,&nbsp;aarch64 |  |
| `busybox-linux-firecracker-raw` | x86_64,&nbsp;aarch64 | `--snapshotter devmapper` |
| `busybox-linux-qemu-raw` | x86_64,&nbsp;aarch64 | `--snapshotter devmapper` |
| `hello-exec-env-linux-firecracker-initrd` | x86_64,&nbsp;aarch64 |  |
| `hello-exec-env-linux-qemu-raw` | x86_64,&nbsp;aarch64 | `--snapshotter devmapper` |
| `hello-world-linux-firecracker-initrd` | x86_64,&nbsp;aarch64 |  |
| `hello-world-linux-qemu-initrd` | x86_64,&nbsp;aarch64 |  |
| `nginx-linux-cloud-hypervisor-raw` | x86_64,&nbsp;aarch64 |  |
| `nginx-linux-firecracker-raw` | x86_64,&nbsp;aarch64 | `--snapshotter devmapper` |
| `nginx-linux-qemu-raw` | x86_64,&nbsp;aarch64 | `--snapshotter devmapper` |
| `readfile-linux-qemu-raw` | x86_64,&nbsp;aarch64 | `--snapshotter devmapper` |
| `redis-linux-firecracker-block` | x86_64,&nbsp;aarch64 |  |
| `redis-linux-qemu-block` | x86_64,&nbsp;aarch64 |  |

The rest of the images in this document are available under
`harbor.nbfc.io/nubificus/urunc/`, unless the table lists the full name, e.g.
`harbor.nbfc.io/nubificus/urunc/nginx-qemu-unikraft-initrd:latest`. The naming
convention used for these images is
`$APPLICATION-$MONITOR-$GUEST-$ADDITIONAL_INFO:tag`.

## Unikraft

| Image | Architectures | Options |
|-------|---------------|---------|
| `docker.io/urunc/hello-hyperlight-unikraft:v[[ versions["hyperlight-unikraft"] ]]` | x86_64 |  |
| `hello-env-firecracker-unikraft-initrd` | x86_64 |  |
| `hello-env-qemu-unikraft-initrd` | x86_64 |  |
| `hello-firecracker-unikraft` | x86_64 |  |
| `hello-qemu-unikraft` | x86_64 |  |
| `httpreply-firecracker-unikraft` | x86_64 |  |
| `nginx-firecracker-unikraft-initrd` | x86_64 |  |
| `nginx-qemu-unikraft-initrd` | x86_64 |  |
| `redis-qemu-unikraft-initrd` | x86_64 |  |

## Rumprun

| Image | Architectures | Options |
|-------|---------------|---------|
| `hello-hvt-rumprun-nonet` | x86_64 | `--snapshotter devmapper` `--network none` |
| `hello-hvt-rumprun` | x86_64 | `--snapshotter devmapper` |
| `hello-spt-rumprun-nonet` | x86_64,&nbsp;aarch64 | `--snapshotter devmapper` `--network none` |
| `hello-spt-rumprun` | x86_64,&nbsp;aarch64 | `--snapshotter devmapper` |
| `nginx-hvt-rumprun-block` | x86_64 |  |
| `nginx-spt-rumprun-block` | x86_64,&nbsp;aarch64 |  |
| `redis-hvt-rumprun-block` | x86_64 |  |
| `redis-hvt-rumprun-raw` | x86_64 | `--snapshotter devmapper` |
| `redis-spt-rumprun-block` | x86_64,&nbsp;aarch64 |  |
| `redis-spt-rumprun-raw` | x86_64,&nbsp;aarch64 | `--snapshotter devmapper` |

## MirageOS

| Image | Architectures | Options |
|-------|---------------|---------|
| `block-test-hvt-mirage` | x86_64 | `--network none` |
| `block-test-spt-mirage` | x86_64,&nbsp;aarch64 | `--network none` |
| `hello-hvt-mirage` | x86_64 | `--network none` |
| `hello-spt-mirage` | x86_64,&nbsp;aarch64 | `--network none` |
| `net-hvt-mirage` | x86_64 |  |
| `net-qemu-mirage` | x86_64 |  |
| `net-spt-mirage` | x86_64,&nbsp;aarch64 |  |

## Mewz

| Image | Architectures | Options |
|-------|---------------|---------|
| `hello-qemu-mewz` | x86_64 | `-m 512M` |
| `hello-server-qemu-mewz` | x86_64 | `-m 512M` |

## Hermit

| Image | Architectures | Options |
|-------|---------------|---------|
| `hello-world-qemu-hermit-initrd` | x86_64 |  |

## FreeBSD

| Image | Architectures | Options |
|-------|---------------|---------|
| `caddy-firecracker-freebsd-block` | x86_64 |  |
| `caddy-firecracker-freebsd-raw` | x86_64 | `--snapshotter devmapper` |
| `caddy-qemu-freebsd-block` | x86_64 |  |
| `caddy-qemu-freebsd-raw` | x86_64 | `--snapshotter devmapper` |

The images for Firecracker require version 1.12 or newer.
