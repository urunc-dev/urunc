# urunc

[![CI](https://img.shields.io/github/actions/workflow/status/urunc-dev/urunc/ci_nightly.yml?branch=main&label=nightly)](https://github.com/urunc-dev/urunc/actions/workflows/ci_nightly.yml?query=branch%3Amain)
[![OpenSSF Best Practices](https://www.bestpractices.dev/projects/10840/badge)](https://www.bestpractices.dev/projects/10840)
[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/urunc-dev/urunc/badge)](https://scorecard.dev/viewer/?uri=github.com/urunc-dev/urunc)

Welcome to `urunc`, the container runtime for sandboxing untrusted workloads
with a wide range of guests and sandboxing technologies, without sacrificing
boot time, density or resource efficiency.

`urunc` is an OCI container runtime that runs every container in its own
minimal sandbox, either in the form of a virtual machine or as a software-based
sandbox. It supports a wide variety of kernels for the sandbox, from unikernels
to generic kernels like Linux and BSD. Everything is packaged as OCI images and
can be managed with Docker, containerd or Kubernetes, like any other container.

The main difference between `urunc` and other container runtimes is that,
instead of spawning a simple process, it uses a Virtual Machine Monitor (VMM)
or a sandbox monitor to run the guest. The monitor becomes the process of the
container, and `urunc` does not require any agent inside the guest or alongside
the monitor process.

`urunc` is a [Cloud Native Computing Foundation](https://cncf.io) sandbox
project.

![Running NGINX as a Unikraft unikernel with Docker and urunc](docs/assets/images/urunc-docker.gif)

## Quick start

The fastest way to try out `urunc` is with [Docker](https://docs.docker.com/engine/install/)
and Firecracker, on a Linux host with KVM. Install Firecracker and the binaries
of the latest `urunc` release, after verifying their SHA-256 checksums (this
needs `jq`):

```bash
ARCH="$(uname -m)"
VERSION="v1.7.0"
ARCHIVE="firecracker-${VERSION}-${ARCH}.tgz"
release_url="https://github.com/firecracker-microvm/firecracker/releases/download/${VERSION}"
curl -fsSLO ${release_url}/${ARCHIVE}
curl -fsSL ${release_url}/${ARCHIVE}.sha256.txt | sha256sum -c && \
  tar --no-same-owner -xzf ${ARCHIVE} && \
  sudo install -m 755 release-${VERSION}-${ARCH}/firecracker-${VERSION}-${ARCH} /usr/local/bin/firecracker
rm -rf release-${VERSION}-${ARCH} ${ARCHIVE}

RELEASE=$(curl -fsSL https://api.github.com/repos/urunc-dev/urunc/releases/latest)
for bin in urunc containerd-shim-urunc-v2; do
  FILE="${bin}_static_$(dpkg --print-architecture)"
  ASSET=$(printf '%s' "${RELEASE}" | jq -c --arg name "${FILE}" '.assets[] | select(.name == $name)')
  DIGEST=$(echo "${ASSET}" | jq -r .digest)
  curl -fsSL "$(echo "${ASSET}" | jq -r .browser_download_url)" -o ${FILE}
  echo "${DIGEST#sha256:}  ${FILE}" | sha256sum -c && \
    sudo install -m 755 ${FILE} /usr/local/bin/${bin}
  rm -f ${FILE}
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
the [installation guide](https://urunc.io/installation/), and for an existing
Kubernetes cluster, the [k8s
guide](https://urunc.io/tutorials/How-to-urunc-on-k8s/).

## Supported platforms

`urunc` is available on GNU/Linux for x86\_64 and aarch64. The following guests
and monitors are supported:

| Guest    | VM/Sandbox Monitor                       | Arch        | Storage                                                                      |
| -------- | ---------------------------------------- | ----------- | ---------------------------------------------------------------------------- |
| Rumprun  | Solo5-hvt, Solo5-spt                     | x86,aarch64 | Block/Devmapper                                                              |
| Unikraft | QEMU, Firecracker, Hyperlight            | x86         | Initrd, 9pfs (QEMU)                                                          |
| MirageOS | QEMU, Solo5-hvt, Solo5-spt               | x86,aarch64 | Block (Solo5)                                                                |
| Mewz     | QEMU                                     | x86         | In-memory                                                                    |
| Linux    | QEMU, Firecracker, Cloud Hypervisor, hvi | x86,aarch64 | Initrd, Block/Devmapper, 9pfs (QEMU), Virtiofs (QEMU, Cloud Hypervisor, hvi) |
| Hermit   | QEMU                                     | x86         | Initrd                                                                       |
| FreeBSD  | QEMU, Firecracker                        | x86         | Block/Devmapper, 9pfs (QEMU)                                                 |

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

We will be very happy to receive any feedback and any kind of contribution for
`urunc`. For more details, please take a look at [`urunc`'s contributing
document](https://urunc.io/developer-guide/contribute/). Bugs and feature
requests are tracked in [GitHub issues](https://github.com/urunc-dev/urunc/issues),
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
- Invitation: [get the meeting invitation](https://zoom-lfx.platform.linuxfoundation.org/meeting/91431746302?password=92a8b698-8d9d-43d3-9037-450804362208&invite=true)
- Chat: [the urunc channel in the CNCF Slack](https://cloud-native.slack.com/archives/C08V201G35J)
- Recordings: [the urunc Community Meetings playlist](https://www.youtube.com/playlist?list=PLkiTXtxrNDBmQvJQk9ryLqDEKu8qTsEEv) on YouTube
- Mailing list: [cncf-urunc-maintainers](https://lists.cncf.io/g/cncf-urunc-maintainers)

See [ADOPTERS.md](ADOPTERS.md) for the organizations that use `urunc`. If you use
`urunc`, please consider adding yourself to the list.

## Publications and talks

A part of our work in `urunc` has been published in the EuroSys'24 SESAME
workshop, under the title [Sandboxing Functions for Efficient and Secure
Multi-tenant Serverless Deployments](https://dl.acm.org/doi/10.1145/3642977.3652096).
Feel free to ask us if you cannot access the paper.

We also present `urunc` at open source conferences and events. The [community
page](https://urunc.io/community/#publications-and-talks) lists all the talks.
A small sample follows:

- [ASPLOS 2027, tutorial](https://www.asplos-conference.org/asplos2027/workshops-and-tutorials/)
  (upcoming, April 2027): From prototype to pod: plugging sandboxing research
  into the cloud-native stack with `urunc`
- [EuroBSDCon 2026](https://events.eurobsdcon.org/2026/talk/JHXWDC/): Running
  BSD workloads in Linux environments as OCI containers
- [KubeCon + CloudNativeCon Europe 2026, project lightning
  talk](https://kccnceu2026.sched.com/event/2EFwj/project-lightning-talk-urunc-the-new-kid-in-the-block-of-sandboxed-container-runtimes-charalampos-mainas-maintainer):
  `urunc`: The new kid in the block of sandboxed container runtimes
- [FOSDEM 2025, WASM devroom](https://fosdem.org/2025/schedule/event/fosdem-2025-6292-wasm-meets-unikernels-secure-and-efficient-cloud-native-deployments/):
  WASM meets unikernels: secure and efficient cloud-native deployments
- [FOSDEM 2025, Containers devroom](https://fosdem.org/2025/schedule/event/fosdem-2025-6284-less-overhead-strong-isolation-running-containers-in-minimal-specialized-linux-vms/):
  Less overhead, strong isolation: running containers in minimal specialized
  Linux VMs
- [KubeCon + CloudNativeCon Europe 2024](https://kccnceu2024.sched.com/event/1YeRd/unikernels-in-k8s-performance-and-isolation-for-serverless-computing-with-knative-anastassios-nanos-ioannis-plakas-nubis-pc):
  Unikernels in K8s: performance and isolation for serverless computing with
  Knative
- [Open Source Summit Europe 2023](https://osseu2023.sched.com/event/1OGgY/urunc-a-unikernel-container-runtime-georgios-ntoutsos-anastassios-nanos-nubificus-ltd):
  `urunc`: a unikernel container runtime

## Contact

We kindly invite everyone interested in `urunc` to join our
[Slack channel](https://cloud-native.slack.com/archives/C08V201G35J).
To directly communicate with the maintainers, feel free to drop an email to
[`urunc`'s maintainers' mailing list](mailto:cncf-urunc-maintainers@lists.cncf.io).

## License

`urunc` is licensed under the [Apache License 2.0](LICENSE) and it is a [Cloud
Native Computing Foundation](https://cncf.io) sandbox project.
