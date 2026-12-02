# urunc

[![Nightly tests (unit, e2e and Kubernetes)](https://img.shields.io/github/actions/workflow/status/urunc-dev/urunc/ci_nightly.yml?branch=main&label=nightly%20tests%20%28unit%2C%20e2e%2C%20k8s%29)](https://github.com/urunc-dev/urunc/actions/workflows/ci_nightly.yml?query=branch%3Amain)
[![Build](https://img.shields.io/github/actions/workflow/status/urunc-dev/urunc/ci_main.yml?branch=main&label=build)](https://github.com/urunc-dev/urunc/actions/workflows/ci_main.yml?query=branch%3Amain)
[![urunc-deploy image](https://img.shields.io/github/actions/workflow/status/urunc-dev/urunc/build-trigger.yml?branch=main&label=urunc-deploy%20image)](https://github.com/urunc-dev/urunc/actions/workflows/build-trigger.yml?query=branch%3Amain)
[![Documentation](https://img.shields.io/github/actions/workflow/status/urunc-dev/urunc/publish_docs.yml?branch=main&label=docs)](https://github.com/urunc-dev/urunc/actions/workflows/publish_docs.yml?query=branch%3Amain)

[![OpenSSF Best Practices](https://www.bestpractices.dev/projects/10840/badge)](https://www.bestpractices.dev/projects/10840)
[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/urunc-dev/urunc/badge)](https://scorecard.dev/viewer/?uri=github.com/urunc-dev/urunc)
[![CLOMonitor](https://img.shields.io/endpoint?url=https://clomonitor.io/api/projects/cncf/urunc/badge)](https://clomonitor.io/projects/cncf/urunc)
[![CodeQL](https://img.shields.io/github/actions/workflow/status/urunc-dev/urunc/codeql.yml?branch=main&label=CodeQL)](https://github.com/urunc-dev/urunc/actions/workflows/codeql.yml?query=branch%3Amain)
[![Fuzzing](https://img.shields.io/github/actions/workflow/status/urunc-dev/urunc/fuzz_batch.yml?branch=main&label=fuzzing)](https://github.com/urunc-dev/urunc/actions/workflows/fuzz_batch.yml?query=branch%3Amain)

[![CNCF sandbox project](https://img.shields.io/badge/CNCF-sandbox-446CA9?logo=cncf&logoColor=white)](https://www.cncf.io/projects/urunc/)
[![Latest release](https://img.shields.io/github/v/release/urunc-dev/urunc)](https://github.com/urunc-dev/urunc/releases/latest)
[![Commit activity](https://img.shields.io/github/commit-activity/m/urunc-dev/urunc)](https://github.com/urunc-dev/urunc/graphs/commit-activity)
[![Go Reference](https://pkg.go.dev/badge/github.com/urunc-dev/urunc/pkg/unikontainers.svg)](https://pkg.go.dev/github.com/urunc-dev/urunc/pkg/unikontainers)
[![License](https://img.shields.io/github/license/urunc-dev/urunc)](LICENSE)
[![Slack](https://img.shields.io/badge/Slack-%23urunc-4A154B?logo=slack&logoColor=white)](https://cloud-native.slack.com/archives/C08V201G35J)

Welcome to `urunc`, the "runc for unikernels". `urunc` is a [Cloud Native
Computing Foundation](https://cncf.io) sandbox project.

## Table of Contents

1. [Introduction](#introduction)
2. [Quick start](#quick-start)
3. [Installation guide](#installation-guide)
4. [Documentation](#documentation)
5. [Supported platforms](#supported-platforms)
6. [Running on k8s](#running-on-k8s)
7. [Publications and talks](#publications-and-talks)
8. [Bug reporting](#bug-reporting)
9. [Roadmap](#roadmap)
10. [Community and Meetings](#community-and-meetings)
11. [Adopters](#adopters)
12. [Contributing](#contributing)
13. [Security policy](#security-policy)
14. [Changelog](#changelog)
15. [License](#license)
16. [Contact](#contact)

## Introduction

`urunc` is an OCI container runtime that runs every container as a lightweight
virtual machine, or inside a software-based sandbox. The main goal of `urunc` is
to bridge the gap between unikernels and containerized environments and to
become "runc for unikernels". Unikernels, as well as minimal Linux or FreeBSD
guests, are packaged inside OCI-compatible images and `urunc` launches them on
top of the underlying Virtual Machine or sandbox monitors, while offering
compatibility with the Container Runtime Interface (CRI). Thus, developers and
administrators can package, deliver, deploy and manage such workloads using
familiar cloud-native practices.

For the above purpose `urunc` acts as any other OCI runtime. The main
difference of `urunc` with other container runtimes is that instead of spawning
a simple process, it uses a Virtual Machine Monitor (VMM) or a sandbox monitor
to run the guest. The monitor becomes the process of the container and `urunc`
does not require any agent inside the guest. The only extra process is
`virtiofsd`, when the rootfs of the guest is shared through virtiofs.

For more information, please check [what `urunc` is](https://urunc.io/overview/),
along with [how it compares](https://urunc.io/overview/#how-it-compares) with
other container runtimes and [when not to use
it](https://urunc.io/overview/#when-not-to-use-urunc).

![demo](docs/assets/images/urunc-nerdctl-example.gif)

## Quick start

The easiest and fastest way to try out `urunc` is with Docker.
Before doing so, please make sure that the host system satisfies the
following dependencies:

- [Docker](https://docs.docker.com/engine/install/ubuntu/)
- [Qemu](https://www.qemu.org/)
- `urunc` and `containerd-shim-urunc-v2` binaries.

Install Docker:

```bash
curl -fsSL https://get.docker.com -o get-docker.sh
sudo sh get-docker.sh
rm get-docker.sh
sudo groupadd docker # The group might already exist
sudo usermod -aG docker $USER
```

Please log out and log back in to the shell, in order to be able to use Docker
without `sudo`.

Install `urunc` from source:

```bash
sudo apt install -y git make
git clone https://github.com/urunc-dev/urunc.git
docker run --rm -ti -v $PWD/urunc:/urunc -w /urunc golang:1.27.3 bash -c "git config --global --add safe.directory /urunc && make"
sudo make -C urunc install
```

Install Qemu:

```bash
sudo apt install -y qemu-system
```

`urunc` creates a minimal execution environment for each monitor, which by
default contains no host libraries. However, since the Qemu package is
dynamically linked, it cannot start without its shared libraries. Therefore,
the host directories with Qemu's libraries need to be listed in the `host_libs`
field of [`urunc`'s
configuration](https://urunc.io/configuration/#monitor-fields). Moreover,
Qemu's data files (e.g. BIOS) need to be listed in the `data_files` field. For
example, on Debian and Ubuntu (x86_64), the following configuration lists the
data files of Unikraft and Linux guests and a coarse-grained selection of host
libraries:

```bash
sudo mkdir -p /etc/urunc
sudo tee -a /etc/urunc/config.toml > /dev/null <<'EOF'
[monitors.qemu]
data_files = ["/usr/share/seabios/bios-256k.bin",
              "/usr/share/qemu/kvmvapic.bin",
              "/usr/share/qemu/multiboot_dma.bin",
              "/usr/share/qemu/linuxboot_dma.bin",
              "/usr/lib/ipxe/qemu/efi-virtio.rom"]
host_libs = ["/lib", "/lib64", "/usr/lib"]
EOF
```

The `host_libs` and `data_files` fields exist on the `main` branch, which we
built above, and in the [nightly
release](https://github.com/urunc-dev/urunc/releases/tag/nightly), but not in
`v0.8.1`.

On arm64, leave out `/lib64`, which does not exist there, since every listed
path must exist on the host.

Please use a much more fine-grained list of libraries in production: the files
that `ldd` shows for Qemu. On Debian and Ubuntu (x86_64), the following command
prints them:

```bash
ldd /usr/bin/qemu-system-x86_64 | grep -o '/[^ ]*'
```

Now we are ready to run Nginx as a Unikraft unikernel using Docker and `urunc`:

```console
$ docker run --rm -d --runtime io.containerd.urunc.v2 harbor.nbfc.io/nubificus/urunc/nginx-qemu-unikraft-initrd:latest
87929ac7cf3cc832c5fb9a4f1aaf0244fe6e78164953ba36f2924a9bd486f611
```

We can inspect the container and get its IP address:

```console
$ docker inspect 87929ac7cf3cc832c5fb9a4f1aaf0244fe6e78164953ba36f2924a9bd486f611 | grep IPAddress
                    "IPAddress": "172.17.0.2",
```

Finally, we can curl the Nginx server running inside Unikraft with:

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

For containerd and nerdctl, please check the [quickstart
guide](https://urunc.io/quickstart/#using-containerd-and-nerdctl).

## Installation guide

For a full setup, with all the supported monitors, please follow the
[installation guide](https://urunc.io/installation/). The [sample
images](https://urunc.io/Sample-images/) are ready to run and cover all the
supported guests.

## Documentation

We keep up-to-date documentation for `urunc` at
[urunc.io](https://urunc.io/). We use [mkdocs](https://www.mkdocs.org/) to
render `urunc`'s documentation. Hence, you can also have a local preview of
the documentation by running either `make docs` or `make docs_container`.

In the first case, `make docs` will execute `mkdocs serve`. Take a note of the
URL where the docs will be served, in the output of the command
(i.e. http://127.0.0.1:8000). It is important to note that `mkdocs`,
`mkdocs-material` and all the plugins that the documentation uses must be
installed. We can install them with:

```bash
pip3 install --require-hashes -r requirements-build.txt
pip3 install --require-hashes --no-build-isolation -r requirements.txt
```

In the second case, a container with all dependencies will start serving
the documentation at http://127.0.0.1:8000.

## Supported platforms

At the moment, `urunc` is available on GNU/Linux for x86\_64 and aarch64
architectures. In addition, the following table provides an overview of the
currently supported guests and VM/sandbox monitors:

| Guest    | VM/Sandbox Monitor                  | Arch        | Storage                                                                 |
| -------- | ----------------------------------- | ----------- | ----------------------------------------------------------------------- |
| Rumprun  | Solo5-hvt, Solo5-spt                | x86,aarch64 | Block/Devmapper                                                         |
| Unikraft | Qemu, Firecracker, Hyperlight       | x86         | Initrd, 9pfs (Qemu)                                                     |
| MirageOS | Qemu, Solo5-hvt, Solo5-spt          | x86,aarch64 | Block (Solo5)                                                           |
| Mewz     | Qemu                                | x86         | In-memory                                                               |
| Linux    | Qemu, Firecracker, Cloud-Hypervisor | x86,aarch64 | Initrd, Block/Devmapper, 9pfs (Qemu), Virtiofs (Qemu, Cloud-Hypervisor) |
| Hermit   | Qemu                                | x86         | Initrd                                                                  |
| FreeBSD  | Qemu, Firecracker                   | x86         | Block/Devmapper, 9pfs (Qemu)                                            |

For more information, please check the [supported
platforms](https://urunc.io/supported-platforms/) page.

We plan to add support for more unikernel frameworks and other platforms too.
Feel free to [contact](#contact) us for a specific unikernel framework or similar
technologies that you would like to see in `urunc`.

## Running on k8s

To use `urunc` with an existing Kubernetes cluster, please follow the
[instructions in the
docs](https://urunc.io/tutorials/How-to-urunc-on-k8s/).

## Publications and talks

A part of our work in `urunc` has been published in EuroSys'24 SESAME workshop,
under the title [Sandboxing Functions for Efficient and Secure Multi-tenant
Serverless Deployments](https://dl.acm.org/doi/10.1145/3642977.3652096). Feel
free to ask us if you cannot have access to the paper.

Furthermore, `urunc` has appeared in various open source summits and events,
such as:

- [Open Source Summit
  2023](https://osseu2023.sched.com/event/1OGgY/urunc-a-unikernel-container-runtime-georgios-ntoutsos-anastassios-nanos-nubificus-ltd)
- [FOSDEM 2024 -- Containers devroom](https://archive.fosdem.org/2024/schedule/event/fosdem-2024-3402-from-containers-to-unikernels-navigating-integration-challenges-in-cloud-native-environments/)
- [KubeCon 2024](https://kccnceu2024.sched.com/event/1YeRd/unikernels-in-k8s-performance-and-isolation-for-serverless-computing-with-knative-anastassios-nanos-ioannis-plakas-nubis-pc)
- [FOSDEM 2025 -- Containers devroom](https://fosdem.org/2025/schedule/event/fosdem-2025-6284-less-overhead-strong-isolation-running-containers-in-minimal-specialized-linux-vms/)
- [FOSDEM 2025 -- WASM devroom](https://fosdem.org/2025/schedule/event/fosdem-2025-6292-wasm-meets-unikernels-secure-and-efficient-cloud-native-deployments/)

## Bug reporting

Please use [GitHub issues](https://github.com/urunc-dev/urunc/issues) to report
any bug. For more info please check the [reporting
bugs](https://urunc.io/developer-guide/contribute/#reporting-bugs) section in
the [contributing](https://urunc.io/developer-guide/contribute/) guide. For
security vulnerabilities, please see the [security policy](#security-policy)
instead.

## Roadmap

We track planned features, improvements, and milestones using [GitHub
Issues](https://github.com/urunc-dev/urunc/issues). You can view the
[Roadmap](https://github.com/orgs/urunc-dev/projects/2) for each one of the
next (or previous) releases by filtering based on the respective milestone.

Have a feature in mind or want to contribute? Open an issue or fire up a
[discussion](https://github.com/urunc-dev/urunc/discussions)!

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

## Adopters

See [ADOPTERS.md](ADOPTERS.md) for the organizations that use `urunc`. If you
use `urunc`, please consider adding yourself to the list.

## Contributing

We will be very happy to receive any feedback and any kind of contributions for
`urunc`. For more details please take a look at [`urunc`'s contributing
document](https://urunc.io/developer-guide/contribute/).

## Security policy

Please do not report security vulnerabilities through public issues or PRs. The
[Security Policy document](https://urunc.io/developer-guide/security/) describes
how to report them privately.

## Changelog

See [CHANGELOG.md](https://github.com/urunc-dev/urunc/blob/main/CHANGELOG.md)
for more information on what changed in the latest and previous releases.

## License

[Apache License 2.0](LICENSE)

## Contact

We kindly invite everyone interested in `urunc` to join our
[Slack channel](https://cloud-native.slack.com/archives/C08V201G35J).
To directly communicate with the maintainers, feel free to drop an email at
[`urunc`'s maintainers' mailing list](mailto:cncf-urunc-maintainers@lists.cncf.io).
