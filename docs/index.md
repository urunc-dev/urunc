---
title: Unikernels and minimal VMs, as containers
hide:
    - navigation
    - toc
---

<div class="home" markdown>

<section class="home-hero" markdown>
<div class="home-wrap" markdown>
<div class="home-hero__grid" markdown>
<div class="home-hero__text" markdown>

<p class="home-eyebrow"><a href="https://cncf.io">CNCF Sandbox project</a></p>

# Every container in its own sandbox

`urunc` is a container runtime that boots each container as a unikernel or a
minimal VM, in about the time of a plain container. Keep the OCI images,
Docker and Kubernetes.
{ .home-lead }

[Get started](getting-started/index.md){ .md-button .md-button--primary }
[What is urunc?](overview.md){ .md-button }

</div>
<div class="home-hero__side" markdown>
<div class="home-demo" markdown>

/// tab | Docker

```console
$ docker run --rm -d --runtime io.containerd.urunc.v2 \
    harbor.nbfc.io/nubificus/urunc/nginx-qemu-unikraft-initrd:latest
```

///

/// tab | nerdctl

```console
$ sudo nerdctl run -d --runtime io.containerd.urunc.v2 \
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

</div>

NGINX as a Unikraft unikernel, on QEMU or Firecracker. The monitor is the
process of the container.
{ .home-hero__note }

</div>
</div>

<ul class="home-claims">
<li><a href="#sandboxed"><span class="home-claims__key">Sandboxed</span> A VM boundary around every container, and a confined monitor</a></li>
<li><a href="#fast-and-lightweight"><span class="home-claims__key">Fast and lightweight</span> Answers 30 ms after <code>runc</code>, with no agent in the guest</a></li>
<li><a href="#flexible"><span class="home-claims__key">Flexible</span> 7 guests and 6 monitors, to pick per container</a></li>
</ul>

</div>
</section>

<section class="home-section" markdown>
<div class="home-wrap" markdown>

<div class="home-row" markdown>
<div class="home-row__text" markdown>

<p class="home-kicker">Sandboxed</p>

## Two walls: the guest and the confined monitor { #sandboxed }

The application runs on its own guest kernel, behind the boundary of a virtual
machine or of a software sandbox. On the host, the monitor is the process of
the container, and `urunc` confines the monitor as well: own namespaces and
rootfs, no host libraries by default, a non-root user and seccomp filters.

[:octicons-arrow-right-24: How urunc confines the monitor](overview.md#a-confined-monitor)

</div>
<div class="home-visual">
<div class="rings" role="img" aria-label="The application runs inside a guest with its own kernel. The guest runs inside the monitor, which has its own rootfs, a non-root user and seccomp filters. The monitor runs inside the namespaces and cgroups of the container, on the Linux kernel of the host.">
<div class="rings__ring"><span class="rings__label"><b>Host</b> Linux kernel</span>
<div class="rings__ring"><span class="rings__label"><b>Container</b> namespaces and cgroups</span>
<div class="rings__ring"><span class="rings__label"><b>Monitor</b> own rootfs, non-root, seccomp</span>
<div class="rings__ring"><span class="rings__label"><b>Guest</b> a kernel of its own</span>
<div class="rings__core">Application</div>
</div>
</div>
</div>
</div>
</div>
</div>
</div>

<div class="home-row" markdown>
<div class="home-row__text" markdown>

<p class="home-kicker">Fast and lightweight</p>

## Starts like a container, and stays as small { #fast-and-lightweight }

The monitor is the process of the container. There is no agent in the guest
and no helper process on the host, so a sandbox costs little more than the
application. NGINX in a Linux guest on Firecracker answers 30 ms after the
same container with `runc`, and a Raspberry Pi 5 ran up to 430 pods, each in
a sandbox of its own.

[:octicons-arrow-right-24: See the benchmarks](benchmarks.md)

</div>
<div class="home-visual">
<div class="bars" role="img" aria-label="Median time from nerdctl run until NGINX answers: 410 ms with runc, 440 ms with urunc and a Linux guest on Firecracker, 457 ms with urunc and a Unikraft guest on Firecracker.">
<p class="bars__title">Time until NGINX answers</p>
<div class="bars__row"><span class="bars__name"><code>runc</code><small>plain container</small></span><span class="bars__track"><span class="bars__fill bars__fill--base" style="--value: 410"></span></span><span class="bars__value">410 ms</span></div>
<div class="bars__row"><span class="bars__name"><code>urunc</code><small>Linux on Firecracker</small></span><span class="bars__track"><span class="bars__fill" style="--value: 440"></span></span><span class="bars__value">440 ms</span></div>
<div class="bars__row"><span class="bars__name"><code>urunc</code><small>Unikraft on Firecracker</small></span><span class="bars__track"><span class="bars__fill" style="--value: 457"></span></span><span class="bars__value">457 ms</span></div>
</div>
<p class="home-visual__note">Median of 10 runs, from <code>nerdctl run</code> to the first HTTP answer. See the <a href="benchmarks/#time-to-the-first-response">setup and the method</a>.</p>
</div>
</div>

<div class="home-row" markdown>
<div class="home-row__text" markdown>

<p class="home-kicker">Flexible</p>

## Your guest and your monitor, per container { #flexible }

The image names the guest to boot and the monitor to boot the guest on. So
one node can run a Unikraft unikernel on Firecracker next to an unmodified
container image over Linux on QEMU. New guests and monitors plug in behind
two small interfaces, on x86_64 and aarch64.

[:octicons-arrow-right-24: See the supported platforms](supported-platforms.md)

</div>
<div class="home-visual">
<div class="matrix">
<p class="matrix__label">Guests</p>
<p class="pills"><a class="pill" href="unikernel-support/#unikraft">Unikraft</a><a class="pill" href="unikernel-support/#mirage">MirageOS</a><a class="pill" href="unikernel-support/#rumprun">Rumprun</a><a class="pill" href="unikernel-support/#hermit">Hermit</a><a class="pill" href="unikernel-support/#mewz">Mewz</a><a class="pill" href="unikernel-support/#linux">Linux</a><a class="pill" href="unikernel-support/#freebsd">FreeBSD</a></p>
<p class="matrix__label">Monitors</p>
<p class="pills"><a class="pill" href="hypervisor-support/#qemu">QEMU</a><a class="pill" href="hypervisor-support/#aws-firecracker">Firecracker</a><a class="pill" href="hypervisor-support/#cloud-hypervisor">Cloud Hypervisor</a><a class="pill" href="hypervisor-support/#hyperlight">Hyperlight</a><a class="pill" href="hypervisor-support/#solo5-hvt">Solo5-hvt</a><a class="pill" href="hypervisor-support/#solo5-spt">Solo5-spt</a></p>
</div>
</div>
</div>

</div>
</section>

<section class="home-section home-section--tint" markdown>
<div class="home-wrap" markdown>

<div class="home-head" markdown>

<p class="home-kicker">The same tools</p>

## Fits the stack that runs your containers

`urunc` is an OCI runtime behind containerd. It takes the same images and
registries, and it works with Docker, nerdctl, Kubernetes and Knative, next to
`runc` on the same node.

</div>

<figure markdown>
[![A client runs a container with Docker, nerdctl or Kubernetes. On the host, containerd pulls the image from a registry and starts the urunc shim, which invokes urunc. For every container, urunc executes a monitor with the guest and the application. The pause container of a pod and the other containers that are not for urunc are handed over to runc.](assets/images/urunc-overview-light.svg#only-light)](assets/images/urunc-overview-light.svg){ .only-wide }
[![A client runs a container with Docker, nerdctl or Kubernetes. On the host, containerd pulls the image from a registry and starts the urunc shim, which invokes urunc. For every container, urunc executes a monitor with the guest and the application. The pause container of a pod and the other containers that are not for urunc are handed over to runc.](assets/images/urunc-overview-dark.svg#only-dark)](assets/images/urunc-overview-dark.svg){ .only-wide }
[![A client runs a container with Docker, nerdctl or Kubernetes. On the host, containerd pulls the image from a registry and starts the urunc shim, which invokes urunc. For every container, urunc executes a monitor with the guest and the application. The pause container of a pod and the other containers that are not for urunc are handed over to runc.](assets/images/urunc-overview-narrow-light.svg#only-light)](assets/images/urunc-overview-narrow-light.svg){ .only-narrow }
[![A client runs a container with Docker, nerdctl or Kubernetes. On the host, containerd pulls the image from a registry and starts the urunc shim, which invokes urunc. For every container, urunc executes a monitor with the guest and the application. The pause container of a pod and the other containers that are not for urunc are handed over to runc.](assets/images/urunc-overview-narrow-dark.svg#only-dark)](assets/images/urunc-overview-narrow-dark.svg){ .only-narrow }
</figure>

[:octicons-arrow-right-24: How it works](design/index.md){ .home-more }

</div>
</section>

<section class="home-section" markdown>
<div class="home-wrap" markdown>

<div class="home-head" markdown>

<p class="home-kicker">Use cases</p>

## Where a small sandbox pays off

</div>

<div class="grid cards use-cases" markdown>

-   :material-shield-lock-outline:{ .lg .middle } **AI agents and untrusted code**

    ---

    Run code that nobody reviewed behind a VM boundary, with access only to
    the files that the container shares.

    [:octicons-arrow-right-24: Sandbox an AI agent](tutorials/ai-agent.md)

-   :material-lightning-bolt-outline:{ .lg .middle } **Serverless and FaaS**

    ---

    Small guests start fast and need little memory, so functions scale out
    and back to zero. `urunc` works with Knative Serving.

    [:octicons-arrow-right-24: Knative and urunc](tutorials/knative.md)

-   :material-source-branch-check:{ .lg .middle } **CI/CD**

    ---

    A throwaway VM for every build or test job. Jobs stay container images,
    so they fit the pipelines and registries already in place.

    [:octicons-arrow-right-24: Run a container](getting-started/index.md)

-   :material-raspberry-pi:{ .lg .middle } **Edge and small devices**

    ---

    Small guests leave room for hundreds of sandboxes on a single board,
    such as a Raspberry Pi 5.

    [:octicons-arrow-right-24: The density benchmark](benchmarks.md#density-on-a-raspberry-pi)

</div>

Not sure if `urunc` fits? Check the [similar projects](similar-projects.md)
and [when not to use urunc](overview.md#when-not-to-use-urunc).
{ .home-aside }

</div>
</section>

<section class="home-band" markdown>
<div class="home-wrap" markdown>

<div class="home-band__text" markdown>

## Built in the open

`urunc` is a [Cloud Native Computing Foundation](https://cncf.io) sandbox
project. Join the monthly meeting, ask in Slack, or open a pull request.

<ul class="home-links">
<li><a href="https://cloud-native.slack.com/archives/C08V201G35J">Slack</a></li>
<li><a href="community/#community-and-meetings">Monthly meeting</a></li>
<li><a href="https://github.com/urunc-dev/urunc">GitHub</a></li>
<li><a href="developer-guide/contribute/">Contribute</a></li>
<li><a href="https://github.com/orgs/urunc-dev/projects/2">Roadmap</a></li>
<li><a href="community/#publications-and-talks">Talks and papers</a></li>
</ul>

</div>

<a class="home-band__cncf" href="https://cncf.io"><img src="assets/images/cncf-white.svg" width="320" height="61" alt="Cloud Native Computing Foundation"></a>

</div>
</section>

</div>
