---
layout: default
title: "Reusing OCI images that contain unikernels"
description: "Reusing OCI images that contain unikernels"
---

# Reusing OCI images that contain unikernels

On this page, we will explain how we can reuse existing OCI images that contain
unikernels to either update or append `urunc` annotations. As an
example, we will use an existing [Unikraft](https://unikraft.org) Unikernel
image from [Unikraft's catalog](https://github.com/unikraft/catalog). The goal
will be to transform this image to an OCI image that `urunc` can handle, by
simply appending the necessary annotations.

Currently only `bunny` supports reusing an existing OCI image. However, both
file formats, `bunnyfile` and Dockerfile-like syntax files, can be used.

!!! note

    The steps below can be easily adjusted to any existing OCI image.

## Finding the image for the monitor

The images of Unikraft's catalog contain one manifest per monitor and
architecture. Docker cannot select one of them by itself and hence we need to use
the digest of the manifest that we want. We can find the one for QEMU over x86
with `jq`:

```console
$ docker buildx imagetools inspect --raw unikraft.org/nginx:1.15 | jq -r '.manifests[] | select(.platform.os == "qemu" and .platform.architecture == "x86_64") | .digest'
sha256:3e11f0ffae93a16b136f9f19b15da77709bc4d27381cab4f04a778cef0bd58ea
```

## Using a `bunnyfile`

In order to append `urunc` annotations to an existing [Unikraft](https://unikraft.org) OCI image,
we can define the `bunnyfile` as:

```yaml title="bunnyfile"
#syntax=harbor.nbfc.io/nubificus/bunny:latest
version: v0.1

platforms:
  framework: unikraft
  monitor: qemu
  architecture: x86

kernel:
  from: unikraft.org/nginx@sha256:3e11f0ffae93a16b136f9f19b15da77709bc4d27381cab4f04a778cef0bd58ea
  path: /unikraft/bin/kernel

cmd: ["-c", "/nginx/conf/nginx.conf"]
```

In the above file we specify the following:

- We want to use a [Unikraft](https://unikraft.org) unikernel that will execute on top of QEMU over x86
  architecture.
- We want to use the unikernel binary `/unikraft/bin/kernel` from the
  `unikraft.org/nginx` OCI image for QEMU.
- We specify the command line for the unikernel as `-c /nginx/conf/nginx.conf`.
  Unikraft adds the name of the application on its own.

With the above file, `bunny` will copy the kernel from the OCI image and set the
`urunc` annotations. We can build the OCI image with the following command:

```bash
docker build -f bunnyfile -t urunc/reuse/nginx-unikraft-qemu:test .
```

## Using a Dockerfile-like syntax

In the case of the Dockerfile-like syntax file, we need to manually specify the
`urunc` annotations, using the respective labels. Therefore, to transform the
above `bunnyfile` to the equivalent `Containerfile`, we can define it as:

```Dockerfile title="Containerfile"
#syntax=harbor.nbfc.io/nubificus/bunny:latest
FROM unikraft.org/nginx@sha256:3e11f0ffae93a16b136f9f19b15da77709bc4d27381cab4f04a778cef0bd58ea AS base

FROM scratch
COPY --from=base /unikraft/bin/kernel /unikraft/bin/kernel

LABEL "com.urunc.unikernel.binary"="/unikraft/bin/kernel"
LABEL "com.urunc.unikernel.unikernelType"="unikraft"
LABEL "com.urunc.unikernel.hypervisor"="qemu"
LABEL "com.urunc.unikernel.mountRootfs"="false"
CMD ["-c", "/nginx/conf/nginx.conf"]
```

In the above file:

- We copy the unikernel binary from the `unikraft.org/nginx` OCI image for QEMU. We
  do not use it as the base of our image, since the snapshotters of containerd do
  not support its platform.
- We manually specify through labels the `urunc` annotations. We set `mountRootfs`
  to `false`, because otherwise [bunny](https://github.com/nubificus/bunny) sets
  it to `true` when the image has neither an initrd nor a block image for `/`.

We can build the OCI image with the following command:

```bash
docker build -f Containerfile -t urunc/reuse/nginx-unikraft-qemu:test .
```

## Running the image

We can run the image of any of the above options with Docker:

```bash
docker run --rm -d --runtime io.containerd.urunc.v2 urunc/reuse/nginx-unikraft-qemu:test
```

and, assuming that the IP of the container is `172.17.0.2`, we should be able to
curl it:

```console
$ curl 172.17.0.2
<!DOCTYPE html>
<html>
<head>
  <title>Hello, world!</title>
</head>
<body>
  <h1>Hello, world!</h1>
  <p>Powered by <a href="http://unikraft.org">Unikraft</a>.</p>
</body>
</html>
```
