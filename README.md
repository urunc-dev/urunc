# urunc

[![CI](https://img.shields.io/github/actions/workflow/status/urunc-dev/urunc/ci_nightly.yml?branch=main&label=nightly)](https://github.com/urunc-dev/urunc/actions/workflows/ci_nightly.yml?query=branch%3Amain)
[![OpenSSF Best Practices](https://www.bestpractices.dev/projects/10840/badge)](https://www.bestpractices.dev/projects/10840)
[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/urunc-dev/urunc/badge)](https://scorecard.dev/viewer/?uri=github.com/urunc-dev/urunc)
[![Release](https://img.shields.io/github/v/release/urunc-dev/urunc)](https://github.com/urunc-dev/urunc/releases/latest)
[![Contributors](https://img.shields.io/github/contributors/urunc-dev/urunc)](https://github.com/urunc-dev/urunc/graphs/contributors)

Welcome to `urunc`, the "runc for unikernels".

`urunc` is an OCI container runtime that runs every container as a lightweight
virtual machine, or inside a software-based sandbox. Unikernels, as well as
minimal Linux or FreeBSD guests, are packaged as OCI images and we can manage
them with Docker, containerd or Kubernetes, like any other container.

The main difference between `urunc` and other container runtimes is that,
instead of spawning a simple process, it uses a Virtual Machine Monitor (VMM) or
a sandbox monitor to run the guest. The monitor becomes the process of the
container and `urunc` does not require any agent inside the guest.

![Running NGINX as a Unikraft unikernel with Docker and urunc](docs/assets/images/urunc-docker.gif)

## Quick start

The fastest way to try out `urunc` is with [Docker](https://docs.docker.com/engine/install/)
and Firecracker, on a Linux host with KVM. Install Firecracker and the binaries
of the latest `urunc` release:

```bash
ARCH="$(uname -m)"
VERSION="v1.7.0"
curl -fsSL https://github.com/firecracker-microvm/firecracker/releases/download/${VERSION}/firecracker-${VERSION}-${ARCH}.tgz | tar -xz
sudo install -m 755 release-${VERSION}-${ARCH}/firecracker-${VERSION}-${ARCH} /usr/local/bin/firecracker

for bin in urunc containerd-shim-urunc-v2; do
  curl -fsSLO https://github.com/urunc-dev/urunc/releases/latest/download/${bin}_static_$(dpkg --print-architecture)
  sudo install -m 755 ${bin}_static_$(dpkg --print-architecture) /usr/local/bin/${bin}
done
```

Then, run NGINX as a Unikraft unikernel (the image is available for x86_64):

```console
$ docker run -d --name nginx --runtime io.containerd.urunc.v2 harbor.nbfc.io/nubificus/urunc/nginx-firecracker-unikraft-initrd:latest
bad58ab82153179c9e327efc4cec3759c73efdec1599ecdff675136e952c4233
$ docker inspect nginx | grep IPAddress
                    "IPAddress": "172.17.0.2",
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

The [quickstart guide](https://urunc.io/quickstart/) describes the setup with
QEMU, as well as with containerd and nerdctl. For all the monitors, please follow
the [installation guide](https://urunc.io/installation/) and for an existing
Kubernetes cluster the [k8s
guide](https://urunc.io/tutorials/How-to-urunc-on-k8s/).

## Supported platforms

`urunc` is available on GNU/Linux for x86\_64 and aarch64. The following guests
and monitors are supported:

| Guest    | VM/Sandbox Monitor                  | Arch        | Storage                                                                 |
| -------- | ----------------------------------- | ----------- | ----------------------------------------------------------------------- |
| Rumprun  | Solo5-hvt, Solo5-spt                | x86,aarch64 | Block/Devmapper                                                         |
| Unikraft | QEMU, Firecracker, Hyperlight       | x86         | Initrd, 9pfs (QEMU)                                                     |
| MirageOS | QEMU, Solo5-hvt, Solo5-spt          | x86,aarch64 | Block (Solo5)                                                           |
| Mewz     | QEMU                                | x86         | In-memory                                                               |
| Linux    | QEMU, Firecracker, Cloud Hypervisor | x86,aarch64 | Initrd, Block/Devmapper, 9pfs (QEMU), Virtiofs (QEMU, Cloud Hypervisor) |
| Hermit   | QEMU                                | x86         | Initrd                                                                  |
| FreeBSD  | QEMU, Firecracker                   | x86         | Block/Devmapper, 9pfs (QEMU)                                            |

Feel free to [contact](#contact) us for a specific unikernel framework or similar
technologies that you would like to see in `urunc`.

## Documentation

The documentation is available at [urunc.io](https://urunc.io/). It covers [how
`urunc` compares](https://urunc.io/overview/#how-it-compares) with other runtimes
and [when not to use it](https://urunc.io/overview/#when-not-to-use-urunc), how to
[build and package images](https://urunc.io/package/) and how to
[configure](https://urunc.io/configuration/) it.

To preview the documentation locally, run `make docs_container`, or install the
Python requirements and run `make docs`:

```bash
pip3 install --require-hashes -r requirements-build.txt
pip3 install --require-hashes --no-build-isolation -r requirements.txt
make docs
```

## Contributing

We will be very happy to receive any feedback and any kind of contributions for
`urunc`. For more details please take a look at [`urunc`'s contributing
document](https://urunc.io/developer-guide/contribute/). Bugs and feature
requests are tracked in [GitHub issues](https://github.com/urunc-dev/urunc/issues)
and the plan for each release in the
[roadmap](https://github.com/orgs/urunc-dev/projects/2). See the
[changelog](CHANGELOG.md) for what changed in each release.

## Security policy

Please do not report security vulnerabilities through public issues or PRs. The
[security policy](https://urunc.io/developer-guide/security/) describes how to
report them privately.

## Community and Meetings

Join us for our monthly open meetings, held every last Wednesday of the month.

- Meeting frequency: Monthly (last Wednesday of the month)
- Time: 15:00 UTC
- Format: Open agenda + roadmap review ([Minutes & Agenda](https://docs.google.com/document/d/1hyFtbIqN__O4epiot-avn5LPDXwOsAX_qAQc2cjhgTE))
- Platform: [LF meetings](https://zoom-lfx.platform.linuxfoundation.org/meeting/91431746302?password=92a8b698-8d9d-43d3-9037-450804362208)
- Invitation: [link](https://zoom-lfx.platform.linuxfoundation.org/meeting/91431746302?password=92a8b698-8d9d-43d3-9037-450804362208&invite=true)
- [Slack channel](https://cloud-native.slack.com/archives/C08V201G35J)

See [ADOPTERS.md](ADOPTERS.md) for the organizations that use `urunc`. If you use
`urunc`, please consider adding yourself to the list.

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

## Contact

We kindly invite everyone interested in `urunc` to join our
[Slack channel](https://cloud-native.slack.com/archives/C08V201G35J).
To directly communicate with the maintainers, feel free to drop an email at
[`urunc`'s maintainers' mailing list](mailto:cncf-urunc-maintainers@lists.cncf.io).

## License

`urunc` is licensed under the [Apache License 2.0](LICENSE) and it is a [Cloud
Native Computing Foundation](https://cncf.io) sandbox project.
