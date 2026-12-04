---
title: Unikernels and minimal VMs, as containers
hide:
    - navigation
    - toc
---

<div class="hero" markdown>

<div class="hero-main" markdown>

<p class="hero-badge"><a href="https://cncf.io">CNCF Sandbox project</a></p>

# Every container in its own sandbox

`urunc` is an open container runtime that runs every container as a guest,
such as a unikernel or a minimal Linux kernel, on the sandbox monitor of your
choice. Keep the OCI images, Docker and Kubernetes.
{ .hero-text }

[Get started](getting-started/index.md){ .md-button .md-button--primary }
[What is urunc?](overview.md){ .md-button }

</div>

<div class="flex-card">
<p class="flex-title">Pick per container</p>
<p class="flex-label">Guests</p>
<p class="pills"><a class="pill" href="unikernel-support/#unikraft">Unikraft</a><a class="pill" href="unikernel-support/#mirage">MirageOS</a><a class="pill" href="unikernel-support/#rumprun">Rumprun</a><a class="pill" href="unikernel-support/#hermit">Hermit</a><a class="pill" href="unikernel-support/#mewz">Mewz</a><a class="pill" href="unikernel-support/#linux">Linux</a><a class="pill" href="unikernel-support/#freebsd">FreeBSD</a></p>
<p class="flex-label">Monitors</p>
<p class="pills"><a class="pill" href="hypervisor-support/#qemu">QEMU</a><a class="pill" href="hypervisor-support/#aws-firecracker">Firecracker</a><a class="pill" href="hypervisor-support/#cloud-hypervisor">Cloud Hypervisor</a><a class="pill" href="hypervisor-support/#hyperlight">Hyperlight</a><a class="pill" href="hypervisor-support/#solo5-hvt">Solo5-hvt</a><a class="pill" href="hypervisor-support/#solo5-spt">Solo5-spt</a></p>
<p class="flex-note">On x86_64 and aarch64, next to <code>runc</code> and the other runtimes of the cluster. See the <a href="supported-platforms/">supported platforms</a> and <a href="similar-projects/">similar projects</a>.</p>
</div>

</div>

/// tab | Docker

```bash
docker run --rm -d --runtime io.containerd.urunc.v2 \
    harbor.nbfc.io/nubificus/urunc/nginx-qemu-unikraft-initrd:latest
```

///

/// tab | nerdctl

```bash
sudo nerdctl run -d --runtime io.containerd.urunc.v2 \
    harbor.nbfc.io/nubificus/urunc/nginx-qemu-unikraft-initrd:latest
```

///

/// tab | Kubernetes

```yaml
apiVersion: v1
kind: Pod
metadata:
  name: nginx-urunc
spec:
  runtimeClassName: urunc
  containers:
  - name: nginx-urunc
    image: harbor.nbfc.io/nubificus/urunc/nginx-firecracker-unikraft-initrd:latest
```

///

<figure markdown>
[![A client runs a container with Docker, nerdctl or Kubernetes. On the host, containerd pulls the image from a registry and starts the urunc shim, which invokes urunc. For every container, urunc executes a monitor with the guest and the application. The pause container of a pod and the other containers that are not for urunc are handed over to runc.](assets/images/urunc-overview-light.svg#only-light)](assets/images/urunc-overview-light.svg)
[![A client runs a container with Docker, nerdctl or Kubernetes. On the host, containerd pulls the image from a registry and starts the urunc shim, which invokes urunc. For every container, urunc executes a monitor with the guest and the application. The pause container of a pod and the other containers that are not for urunc are handed over to runc.](assets/images/urunc-overview-dark.svg#only-dark)](assets/images/urunc-overview-dark.svg)
</figure>

## Use cases

<div class="grid cards use-cases" markdown>

-   :material-shield-lock-outline:{ .lg .middle } **Sandboxing**

    ---

    Run untrusted code, such as AI agents, behind a VM boundary, with a guest
    kernel per container and a confined monitor on the host.

    [:octicons-arrow-right-24: Sandbox an AI agent](tutorials/ai-agent.md)

-   :material-source-branch-check:{ .lg .middle } **CI/CD**

    ---

    A throwaway VM for every build or test job. Jobs stay container images,
    so they fit the pipelines and registries already in place.

    [:octicons-arrow-right-24: Run a container](getting-started/index.md)

-   :material-lightning-bolt-outline:{ .lg .middle } **Serverless and FaaS**

    ---

    Small guests start fast and need little memory, so functions can scale
    out and back to zero. `urunc` works with Knative Serving.

    [:octicons-arrow-right-24: Knative and urunc](tutorials/knative.md)

-   :material-raspberry-pi:{ .lg .middle } **Edge and low-resource devices**

    ---

    Small guests leave room for hundreds of sandboxes on a single board,
    such as a Raspberry Pi 5.

    [:octicons-arrow-right-24: The benchmark](https://nubificus.co.uk/blog/runtime_benchmarking_rpi/)

</div>

## Why urunc

<div class="grid features" markdown>

-   :material-package-variant-closed:{ .lg .middle } **The VM is the container**

    ---

    The monitor is the process of the container, with no agent in the guest.

    [:octicons-arrow-right-24: Learn more](overview.md#the-vm-is-the-container)

-   :material-timer-outline:{ .lg .middle } **Fast**

    ---

    A `urunc` microVM spawns in near-container time.

    [:octicons-arrow-right-24: See the benchmarks](benchmarks.md)

-   :material-feather:{ .lg .middle } **Lightweight**

    ---

    Over 250 microVMs or over 400 unikernels on a single Raspberry Pi 5.

    [:octicons-arrow-right-24: See the numbers](benchmarks.md#density-on-a-raspberry-pi)

-   :material-docker:{ .lg .middle } **The same tools**

    ---

    OCI images and registries, with Docker, nerdctl, Kubernetes and Knative.

    [:octicons-arrow-right-24: Learn more](overview.md#the-same-tools-and-workflows)

-   :material-puzzle-outline:{ .lg .middle } **Flexible and extensible**

    ---

    Pick the guest and the monitor per container, and add new ones as they come.

    [:octicons-arrow-right-24: See the platforms](supported-platforms.md)

-   :material-shield-check-outline:{ .lg .middle } **A confined monitor**

    ---

    Own namespaces and rootfs, no host libraries by default, non-root, seccomp.

    [:octicons-arrow-right-24: Learn more](overview.md#a-confined-monitor)

</div>

Not sure if it fits? Check the [similar projects](similar-projects.md) and
[when not to use it](overview.md#when-not-to-use-urunc).

## Join the community

<div class="grid cards links" markdown>

-   :material-slack:{ .lg .middle } [**Slack**](https://cloud-native.slack.com/archives/C08V201G35J)

-   :material-calendar-month-outline:{ .lg .middle } [**Monthly meeting**](community.md#community-and-meetings)

-   :material-github:{ .lg .middle } [**GitHub**](https://github.com/urunc-dev/urunc)

-   :material-source-pull:{ .lg .middle } [**Contribute**](developer-guide/contribute.md)

-   :material-map-marker-path:{ .lg .middle } [**Roadmap**](https://github.com/orgs/urunc-dev/projects/2)

-   :material-presentation:{ .lg .middle } [**Talks and papers**](community.md#publications-and-talks)

</div>

<hr>

<p align="center">
urunc is a <a href="https://cncf.io">Cloud Native Computing Foundation</a> sandbox project.
</p>

<p align="center">
<img src="assets/images/cncf-color.svg#only-light" width="400" alt="Cloud Native Computing Foundation"/>
<img src="assets/images/cncf-white.svg#only-dark" width="400" alt="Cloud Native Computing Foundation"/>
</p>
