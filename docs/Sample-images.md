# Sample Unikernel OCI images

In this document, you can find sample images of unikernels and other guests,
most of which are used in `urunc`'s end-to-end tests. This might be helpful for
anyone looking to spawn some example unikernels using `urunc`.

We are gradually moving to multi-platform images, as well as enriching this
list with new images.

## Linux

The Linux images of the end-to-end tests are multi-platform and are built in the
[guest-images](https://github.com/urunc-dev/guest-images) repository. The naming
convention used for these images is
`$APPLICATION-$GUEST-$MONITOR-$ROOTFS:tag`:

| Image | Architectures |
|-------|---------------|
| `ghcr.io/urunc-dev/guest-images/busybox-linux-cloud-hypervisor-raw:latest` | x86_64,&nbsp;aarch64 |
| `ghcr.io/urunc-dev/guest-images/busybox-linux-firecracker-raw:latest` | x86_64,&nbsp;aarch64 |
| `ghcr.io/urunc-dev/guest-images/busybox-linux-qemu-raw:latest` | x86_64,&nbsp;aarch64 |
| `ghcr.io/urunc-dev/guest-images/hello-exec-env-linux-firecracker-initrd:latest` | x86_64,&nbsp;aarch64 |
| `ghcr.io/urunc-dev/guest-images/hello-exec-env-linux-qemu-raw:latest` | x86_64,&nbsp;aarch64 |
| `ghcr.io/urunc-dev/guest-images/hello-world-linux-firecracker-initrd:latest` | x86_64,&nbsp;aarch64 |
| `ghcr.io/urunc-dev/guest-images/hello-world-linux-qemu-initrd:latest` | x86_64,&nbsp;aarch64 |
| `ghcr.io/urunc-dev/guest-images/nginx-linux-cloud-hypervisor-raw:latest` | x86_64,&nbsp;aarch64 |
| `ghcr.io/urunc-dev/guest-images/nginx-linux-firecracker-raw:latest` | x86_64,&nbsp;aarch64 |
| `ghcr.io/urunc-dev/guest-images/nginx-linux-qemu-raw:latest` | x86_64,&nbsp;aarch64 |
| `ghcr.io/urunc-dev/guest-images/readfile-linux-qemu-raw:latest` | x86_64,&nbsp;aarch64 |
| `ghcr.io/urunc-dev/guest-images/redis-linux-firecracker-block:latest` | x86_64,&nbsp;aarch64 |
| `ghcr.io/urunc-dev/guest-images/redis-linux-qemu-block:latest` | x86_64,&nbsp;aarch64 |

For the rest of the images in this document, the naming convention is
`$APPLICATION-$MONITOR-$GUEST-$ADDITIONAL_INFO:tag`:

| Image | Architectures |
|-------|---------------|
| `harbor.nbfc.io/nubificus/urunc/busybox-cloud-hypervisor-linux-raw:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/busybox-firecracker-linux-raw:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/busybox-qemu-linux-raw:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/hello-exec-env-firecracker-linux-initrd:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/hello-exec-env-qemu-linux-initrd:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/hello-exec-env-qemu-linux-raw:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/hello-world-firecracker-linux-initrd:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/hello-world-qemu-linux-initrd:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/nginx-cloud-hypervisor-linux-raw:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/nginx-firecracker-linux-block:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/nginx-firecracker-linux-raw:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/nginx-qemu-linux-block:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/nginx-qemu-linux-raw:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/redis-firecracker-linux-block:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/redis-firecracker-linux-raw:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/redis-qemu-linux-block:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/redis-qemu-linux-raw:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/whoami-firecracker-linux-initrd:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/whoami-qemu-linux-initrd:latest` | x86_64 |

## Unikraft

| Image | Architectures |
|-------|---------------|
| `docker.io/urunc/hello-hyperlight-unikraft:v0.18.0` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/dns-test-qemu-unikraft-initrd:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/hello-env-firecracker-unikraft-initrd:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/hello-env-qemu-unikraft-initrd:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/hello-firecracker-unikraft:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/hello-qemu-unikraft:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/httpreply-firecracker-unikraft:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/nginx-firecracker-unikraft-initrd:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/nginx-qemu-unikraft-initrd:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/readfile-qemu-unikraft-raw:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/redis-qemu-unikraft-initrd:latest` | x86_64 |

## Rumprun

| Image | Architectures |
|-------|---------------|
| `harbor.nbfc.io/nubificus/urunc/hello-hvt-rumprun-nonet:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/hello-hvt-rumprun:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/hello-spt-rumprun-nonet:latest` | x86_64,&nbsp;aarch64 |
| `harbor.nbfc.io/nubificus/urunc/hello-spt-rumprun:latest` | x86_64,&nbsp;aarch64 |
| `harbor.nbfc.io/nubificus/urunc/nginx-hvt-rumprun-block:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/nginx-spt-rumprun-block:latest` | x86_64,&nbsp;aarch64 |
| `harbor.nbfc.io/nubificus/urunc/redis-hvt-rumprun-block:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/redis-hvt-rumprun-raw:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/redis-spt-rumprun-block:latest` | x86_64,&nbsp;aarch64 |
| `harbor.nbfc.io/nubificus/urunc/redis-spt-rumprun-raw:latest` | x86_64,&nbsp;aarch64 |

## MirageOS

| Image | Architectures |
|-------|---------------|
| `harbor.nbfc.io/nubificus/urunc/block-test-hvt-mirage:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/block-test-spt-mirage:latest` | x86_64,&nbsp;aarch64 |
| `harbor.nbfc.io/nubificus/urunc/hello-hvt-mirage:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/hello-spt-mirage:latest` | x86_64,&nbsp;aarch64 |
| `harbor.nbfc.io/nubificus/urunc/net-hvt-mirage:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/net-qemu-mirage:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/net-spt-mirage:latest` | x86_64,&nbsp;aarch64 |

## Mewz

| Image | Architectures |
|-------|---------------|
| `harbor.nbfc.io/nubificus/urunc/hello-qemu-mewz:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/hello-server-qemu-mewz:latest` | x86_64 |

## Hermit

| Image | Architectures |
|-------|---------------|
| `harbor.nbfc.io/nubificus/urunc/hello-world-qemu-hermit-initrd:latest` | x86_64 |

## FreeBSD

| Image | Architectures |
|-------|---------------|
| `harbor.nbfc.io/nubificus/urunc/caddy-firecracker-freebsd-block:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/caddy-firecracker-freebsd-raw:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/caddy-qemu-freebsd-block:latest` | x86_64 |
| `harbor.nbfc.io/nubificus/urunc/caddy-qemu-freebsd-raw:latest` | x86_64 |
