# Building and packaging unikernels

The [OCI (Open Container Initiative) image
format](https://github.com/opencontainers/image-spec) is a standardized
specification for packaging and distributing containerized applications across
different platforms and container runtimes. It defines a common structure for
container images, including their metadata, layers, and filesystem content.

Since `urunc` is an OCI-compatible container runtime, it expects the guest
to be placed inside an OCI container image. Nevertheless, in order to
differentiate between traditional container images and guest OCI images,
`urunc` makes use of annotations or a metadata file (`urunc.json`) inside the
container's rootfs.

To facilitate the process, we provide various tools that build and package a guest
binary, along with the application's necessary files in a container image and
set the respective annotations. In particular, we can produce an OCI image with
all `urunc`'s annotations using:

1. [bunny](https://github.com/nubificus/bunny), a tool that builds and packages unikernels
   using buildkit's LLB and can also act as a frontend for
   [buildkit](https://github.com/moby/buildkit?tab=readme-ov-file#output).
2. [bunix](https://github.com/nubificus/bunix), which uses [Nix
   packages](https://github.com/NixOS/nix) to package a unikernel as an OCI image.

In this section, we will first explain all the annotations that `urunc`
expects, in order to handle guests and describe how to build and package
guests as OCI images using the aforementioned tools.

**Quick links:**

- [Packaging pre-built unikernels](pre-built.md)
- [Reusing OCI images that contain unikernels](reuse.md)
- [Packaging the root filesystem of a unikernel](rootfs.md)

## Annotations

[OCI
annotations](https://github.com/opencontainers/image-spec/blob/main/annotations.md)
are key-value metadata used to describe and provide additional
context for container images and runtime configurations within the OCI
specification. Using these annotations developers can
embed non-essential information about containers, such as version details,
licensing, build information, or custom runtime parameters, without affecting
the core functionality of the container itself.
The annotations can be placed in several components of the specification.
However, in the case of `urunc` we are interested in annotations that can
reach the container runtime.

Using these annotations `urunc` receives information regarding the type of the
guest, the sandbox monitor to use and more. For the time being, the
required annotations are the following:

- `com.urunc.unikernel.unikernelType`: The type of the guest. Currently
  supported values: a) `unikraft`, b) `rumprun`, c) `mirage`, d) `mewz`, e)
  `linux`, f) `hermit`, g) `freebsd`.
- `com.urunc.unikernel.hypervisor`: The sandbox monitor to run the
  guest. Currently supported values: a) `qemu`, b) `firecracker`, c)
  `cloud-hypervisor`, d) `spt`, e) `hvt`, f) `hyperlight-unikraft`, g) `hvi`.
- `com.urunc.unikernel.binary`: The path to the guest binary inside the
  container's rootfs. Optional for `hyperlight-unikraft`, whose `hluk` boots
  an embedded kernel when the image ships none.

Apart from the above, `urunc` accepts the following optional annotations:

- `com.urunc.unikernel.initrd`: The path to the initrd of the guest inside
  the container's rootfs.
- `com.urunc.unikernel.snapshot`: The path to a directory inside the
  container's rootfs holding a saved snapshot of the guest. Only supported by
  `hyperlight-unikraft`, in place of the `binary` and `initrd` annotations.
- `com.urunc.unikernel.unikernelVersion`: The version of the unikernel framework
  (e.g. 0.17.0).
- `com.urunc.unikernel.block`: The path to a block image inside the container's
  rootfs, which will get attached to the guest. It requires the
  `blkMntPoint` annotation too.
- `com.urunc.unikernel.blkMntPoint`: The mount point of the block image to
  attach in the guest.
- `com.urunc.unikernel.mountRootfs`: A boolean value that if it is `true`,
  requests from `urunc` to mount the container's image rootfs in the guest
  (either as a block device or through shared-fs).
- `com.urunc.unikernel.hyperlightPorts`: The ports a `hyperlight-unikraft`
  guest may serve on, as a comma-separated list of ports and `LOW-HIGH` ranges
  (e.g. `8080,9000-9100`). Without it the guest serves on any port, as a
  container does. Only supported by `hyperlight-unikraft`.
- `com.urunc.unikernel.advertiseDNS`: Controls whether urunc passes the DNS
  server from the container's `/etc/resolv.conf` through guest boot parameters.
  It currently applies only to MirageOS and is disabled by default. Enable it
  only for Mirage unikernels built with a DNS client that accepts `--dns-servers`.
- `com.urunc.unikernel.solo5NetDev`: The name of the network device that a
  MirageOS unikernel declares for Solo5. The default is `service`.
- `com.urunc.unikernel.solo5BlkDev`: The name of the block device that a
  MirageOS unikernel declares for Solo5. The default is `storage`.
- `com.urunc.unikernel.vAccel` and `com.urunc.unikernel.RPCAddress`: They enable
  vAccel for the container and set the address of the vAccel agent. For more
  information, please check the [vAccel
  tutorial](../tutorials/Running-vaccel-with-urunc.md).

Not every guest can run on top of every monitor. The supported combinations
are listed in the [supported
platforms](../supported-platforms.md).

Due to the fact that [Docker](https://www.docker.com/) and some high-level
container runtimes do not pass the image annotations to the underlying container
runtime, `urunc` can also read the above information from a file inside the
container's rootfs. The file should be named `urunc.json`, it should be
placed in the root directory of the container's rootfs and it should have a JSON
format with the above information, where the values are base64 encoded. The
vAccel annotations are an exception, since `urunc` never reads them from
`urunc.json`.
`urunc` reads `urunc.json` only when the container lacks one of the required
annotations. Without `urunc.json`, the container is not a urunc container,
and `urunc` hands it to `runc`. A `urunc.json` symlink whose target is missing
inside the container's rootfs counts as a missing `urunc.json`. Any other
`urunc.json`, including any other symlink, must resolve to a regular file of
at most 64 KiB and must hold the required annotations as valid JSON with
base64-encoded values, or the creation of the container fails.

## Tools to construct OCI images with `urunc`'s annotations

As previously mentioned, we currently provide two different tools to build and
package guests in OCI images with `urunc`'s annotations.

### bunny

The following figure shows how [bunny](https://github.com/nubificus/bunny) builds an image for `urunc`:

<figure markdown>
[![docker build with the bunny frontend reads a Containerfile or a bunnyfile. bunny fetches the base image, the kernel or unikernel and the other files, and produces an OCI image that contains the kernel, the rootfs or an initrd, urunit for Linux guests and the urunc annotations.](../assets/images/urunc-build-light.svg#only-light){ width="736" height="440" loading="lazy" }](../assets/images/urunc-build-light.svg){ .only-wide }
[![docker build with the bunny frontend reads a Containerfile or a bunnyfile. bunny fetches the base image, the kernel or unikernel and the other files, and produces an OCI image that contains the kernel, the rootfs or an initrd, urunit for Linux guests and the urunc annotations.](../assets/images/urunc-build-dark.svg#only-dark){ width="736" height="440" loading="lazy" }](../assets/images/urunc-build-dark.svg){ .only-wide }
[![docker build with the bunny frontend reads a Containerfile or a bunnyfile. bunny fetches the base image, the kernel or unikernel and the other files, and produces an OCI image that contains the kernel, the rootfs or an initrd, urunit for Linux guests and the urunc annotations.](../assets/images/urunc-build-narrow-light.svg#only-light){ width="360" height="856" loading="lazy" }](../assets/images/urunc-build-narrow-light.svg){ .only-narrow }
[![docker build with the bunny frontend reads a Containerfile or a bunnyfile. bunny fetches the base image, the kernel or unikernel and the other files, and produces an OCI image that contains the kernel, the rootfs or an initrd, urunit for Linux guests and the urunc annotations.](../assets/images/urunc-build-narrow-dark.svg#only-dark){ width="360" height="856" loading="lazy" }](../assets/images/urunc-build-narrow-dark.svg){ .only-narrow }
</figure>


In an effort to simplify the process of building various unikernels, we built
[bunny](https://github.com/nubificus/bunny). Apart from building unikernels [bunny](https://github.com/nubificus/bunny)
can also pack existing unikernels (whether locally or from OCI images) as OCI images
for `urunc`. At its core [bunny](https://github.com/nubificus/bunny) leverages
[buildkit's LLB](https://github.com/moby/buildkit?tab=readme-ov-file#exploring-llb),
allowing us to create OCI images from any type of file. Currently [bunny](https://github.com/nubificus/bunny) can
process two formats of files: a) the typical Dockerfile-like syntax files and b)
`bunnyfile`, a specialized YAML-based file.

In the case of Dockerfile-like files, [bunny](https://github.com/nubificus/bunny)
supports the standard Containerfile/Dockerfile syntax. Compared to the default
frontend of buildkit, [bunny](https://github.com/nubificus/bunny) performs the
following extra steps, in order to produce an image for `urunc`:

- All labels are added as annotations to the container's image. They are also
  added to a special `urunc.json` inside the container's image rootfs.
- If the labels do not set the type of the guest or the monitor,
  [bunny](https://github.com/nubificus/bunny) uses `linux` and `qemu`
  respectively.
- If the labels do not set the guest binary,
  [bunny](https://github.com/nubificus/bunny) adds a Linux kernel for the
  selected monitor (`qemu`, `firecracker` or `cloud-hypervisor`) and sets the
  `com.urunc.unikernel.binary` annotation.
- If the type is `linux`, [bunny](https://github.com/nubificus/bunny) adds
  [urunit](https://github.com/nubificus/urunit) as `/urunit` and prepends it to
  the entrypoint. We can disable this step with `LABEL bunny.urunit=false`.
- If the labels do not set `com.urunc.unikernel.mountRootfs`,
  [bunny](https://github.com/nubificus/bunny) sets it to `true`, unless the
  image uses an initrd or a block image for `/`.

To further extend the functionality and provide a common interface to facilitate
unikernel building, we defined `bunnyfile`. It is a YAML-based special file that
[bunny](https://github.com/nubificus/bunny) transforms to LLB with all the
necessary steps to package the respective unikernel. Furthermore,
[bunny](https://github.com/nubificus/bunny) can also be used to build the
unikernel's rootfs or add files to it.

!!! note

    Support for building unikernels is experimental and not yet part of
    bunny's main branch. Therefore, for the time being, both formats package
    pre-built unikernels.

The current syntax of `bunnyfile` is the following one:

```yaml title="bunnyfile"
#syntax=harbor.nbfc.io/nubificus/bunny:latest   # [1] Set bunnyfile syntax for automatic recognition from buildkit.
version: v0.1                                   # [2] Bunnyfile version.

platforms:                                      # [3] The target platform for building/packaging.
  framework: unikraft                           # [3a] The unikernel framework.
  version: v0.15.0                              # [3b] The version of the unikernel framework.
  monitor: qemu                                 # [3c] The hypervisor/VMM or any other kind of monitor.
  architecture: x86                             # [3d] The target architecture.

rootfs:                                         # [4] (Optional) Specifies the rootfs of the unikernel.
  from: local                                   # [4a] (Optional) The source or base of the rootfs: scratch (default), local or an OCI image.
  path: initrd                                  # [4b] (Required if from is local) The path in the source, where the prebuilt rootfs file resides.
  type: initrd                                  # [4c] (Optional) The type of rootfs: initrd, raw or block.
  include:                                      # [4d] (Optional) A list of files to include in the rootfs, in one of two formats:
    - src:dst                                   #      A file from the local build context.
    - from: nginx:latest                        #      A file from an OCI image (or local).
      source: src
      destination: dst

kernel:                                         # [5] Specify a prebuilt kernel to use
  from: local                                   # [5a] Specify the source of a prebuilt kernel.
  path: kernel                                  # [5b] The path where the kernel image resides.

envs:                                           # [6] (Optional) The environment variables.
  - HOME=/root

cmd: ["hello"]                                  # [7] (Optional) The command line of the app.

entrypoint: ["/init"]                           # [8] (Optional) The entrypoint of the container.

workdir: /app                                   # [9] (Optional) The working directory of the container (absolute path).
```

The above file lists all the supported fields and it is not a file that we can
build, since `include` cannot be combined with a `local` rootfs. If we do not
set `type`, [bunny](https://github.com/nubificus/bunny) uses `initrd` for
Unikraft and `raw` for all other frameworks. If the image that we use as a base
already defines an entrypoint or a command,
[bunny](https://github.com/nubificus/bunny) keeps the ones that the `bunnyfile`
does not set.

!!! note

    [bunny](https://github.com/nubificus/bunny) still accepts the older
    `cmdline` field, only for backwards compatibility. It is ignored if `cmd` is
    set.

For more information regarding the `bunnyfile` please take a look at the
respective section of [bunny's
README](https://github.com/nubificus/bunny?tab=readme-ov-file#the-bunnyfile).
Furthermore, you can find various different examples and use cases for
[bunny](https://github.com/nubificus/bunny) in the [examples directory of
bunny's repository](https://github.com/nubificus/bunny/tree/main/examples).

#### Packaging a unikernel with bunny

Since [bunny](https://github.com/nubificus/bunny) uses
[buildkit](https://github.com/moby/buildkit?tab=readme-ov-file#output) it
supports two modes of execution. In the first mode it acts as a [buildkit
frontend](https://docs.docker.com/build/buildkit/frontend/) and in the second
mode it outputs an LLB which can be passed to `buildctl`. Therefore,
[bunny](https://github.com/nubificus/bunny) depends on
[buildkit](https://github.com/moby/buildkit?tab=readme-ov-file#output), which
should be installed. However, if [docker](https://www.docker.com/) is already
installed, the frontend execution mode of [bunny](https://github.com/nubificus/bunny)
can be used directly without building or installing anything.

It is important to note that if we
want to use [bunny](https://github.com/nubificus/bunny) as a frontend for buildkit,
we need to start the file (either a Containerfile or a `bunnyfile`) with the following line:

```Dockerfile
#syntax=harbor.nbfc.io/nubificus/bunny:<version>
```

/// tab | Dockerfile-like syntax

If we want to package a locally built NGINX Unikraft unikernel, we
can define a Dockerfile-like syntax file as:

```Dockerfile title="Containerfile"
#syntax=harbor.nbfc.io/nubificus/bunny:latest
FROM scratch

COPY nginx-qemu-x86_64-initrd_qemu-x86_64 /unikernel/kernel
COPY rootfs.cpio /unikernel/initrd

LABEL "com.urunc.unikernel.binary"=/unikernel/kernel
LABEL "com.urunc.unikernel.initrd"=/unikernel/initrd
LABEL "com.urunc.unikernel.unikernelType"="unikraft"
LABEL "com.urunc.unikernel.hypervisor"="qemu"
CMD ["-c", "/nginx/conf/nginx.conf"]
```

We can build it with a docker command:

```bash
docker build -f Containerfile -t nubificus/urunc/nginx-unikraft-qemu:test .
```

///

/// tab | bunnyfile

If we want to package the same unikernel, using `bunnyfile`, we have to
define the file as:

```yaml title="bunnyfile"
#syntax=harbor.nbfc.io/nubificus/bunny:latest
version: v0.1

platforms:
  framework: unikraft
  monitor: qemu
  architecture: x86

rootfs:
  from: local
  path: rootfs.cpio

kernel:
  from: local
  path: nginx-qemu-x86_64-initrd_qemu-x86_64

cmd: ["-c", "/nginx/conf/nginx.conf"]
```

and we can build it with a docker command:

```bash
docker build -f bunnyfile -t nubificus/urunc/nginx-unikraft-qemu:test .
```

///

For more information check [bunny's README](https://github.com/nubificus/bunny?tab=readme-ov-file#bunny-build-and-package-unikernels-like-containers).

### bunix

For Nix users, we have created a set of Nix scripts that we maintain in the
[bunix](https://github.com/nubificus/bunix) repository to build container
images for `urunc`. In contrast to the previous tool,
[bunix](https://github.com/nubificus/bunix) uses a nix file to define the
files to package as a container image, along with the `urunc` annotations. In
particular, this file is the `args.nix` file, which expects the following fields:

- name: the name of the container image that Nix will build
- tag: the tag of the container image that Nix will build
- files: a list of key-value pairs with all the files to copy inside the
  container image. The key-value pairs have the following format:
  `"<path-based-on-cwd>" = "<path-inside-container>"`.
- annotations: a list with all the `urunc` annotations.

!!! warning

    For the time being, `bunix` stores the `cmdline` and `mountRoot` fields under
    names that `urunc` does not read. In addition, it always sets `unikernel` as
    the command of the container. Therefore, we need to pass the command line of
    the unikernel when we create the container (e.g.
    `docker run <image> nginx -c /nginx/conf/nginx.conf`) and we cannot use
    `bunix` for containers that need the `com.urunc.unikernel.mountRootfs`
    annotation.

#### Packaging a unikernel with bunix

A necessary requirement to use [bunix](https://github.com/nubificus/bunix)
is the presence of [Nix package manager](https://github.com/NixOS/nix). Then
using [bunix](https://github.com/nubificus/bunix) is as simple as completing
the `args.nix` file.

For example, to package a locally built NGINX Unikraft unikernel running on
top of QEMU, we should set the `args.nix` file as:

```Nix title="args.nix"
{
  name = "nginx-unikraft-qemu";
  tag = "test";
  files = {
    "./nginx-qemu-x86_64-initrd_qemu-x86_64" = "/unikernel/kernel";
    "./rootfs.cpio" = "/unikernel/initrd";
  };
  annotations = {
    unikernelType = "unikraft";
    hypervisor = "qemu";
    binary = "/unikernel/kernel";
    cmdline = "nginx -c /nginx/conf/nginx.conf";
    unikernelVersion = "";
    initrd = "/unikernel/initrd";
    block = "";
    blkMntPoint = "";
  };
}
```

Then we can build the image by simply running the following command
inside the repository:

```bash
nix-build default.nix
```

The above command will create a container image in a tar inside Nix's store. For
easier access to the tar, Nix creates a symlink to the tar file in the CWD. The
symlink will be named `result`. Therefore, we can load the container image with:

```bash
docker load < result
```

Please check [bunix's README](https://github.com/nubificus/bunix) for more information.
