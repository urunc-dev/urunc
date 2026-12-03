---
title: urunc
hide:
    - navigation
    - toc
---

<div class="hero" markdown>

<div class="hero-main" markdown>

<p class="hero-badge"><a href="https://cncf.io">CNCF Sandbox project</a></p>

# VM isolation at container density

`urunc` runs every container in its own unikernel or minimal VM. Same OCI
images, same Docker and Kubernetes, with a per-pod overhead close to `runc`.
{ .hero-text }

[Get started](getting-started/index.md){ .md-button .md-button--primary }
[What is urunc?](overview.md){ .md-button }

</div>

<div class="bench" markdown>

<p class="bench-title">Sandboxed pods on one Raspberry Pi 5</p>
<p class="bench-sub">8 GB of RAM, K3s, a small HTTP server per pod. <code>runc</code>, with no sandbox, fits 487.</p>

<div class="bench-rows">
<div class="bench-row bench-row--urunc"><span class="bench-label"><b>urunc</b> Rumprun on Solo5-spt</span><span class="bench-bar" style="--v:0.883"></span><span class="bench-num">430</span></div>
<div class="bench-row bench-row--urunc"><span class="bench-label"><b>urunc</b> Unikraft on Qemu</span><span class="bench-bar" style="--v:0.544"></span><span class="bench-num">265</span></div>
<div class="bench-row bench-row--urunc"><span class="bench-label"><b>urunc</b> Linux on Firecracker</span><span class="bench-bar" style="--v:0.431"></span><span class="bench-num">210</span></div>
<div class="bench-row"><span class="bench-label"><b>gVisor</b> </span><span class="bench-bar" style="--v:0.361"></span><span class="bench-num">176</span></div>
<div class="bench-row"><span class="bench-label"><b>Kata</b> Firecracker</span><span class="bench-bar" style="--v:0.133"></span><span class="bench-num">65</span></div>
<div class="bench-row"><span class="bench-label"><b>Kata</b> Qemu</span><span class="bench-bar" style="--v:0.043"></span><span class="bench-num">21</span></div>
</div>

<p class="bench-note">Maximum pods that the node runs reliably. From our <a href="https://nubificus.co.uk/blog/runtime_benchmarking_rpi/">May 2026 experiment</a>; new numbers are on the way.</p>

</div>

</div>

/// tab | Docker

```bash
docker run --rm -d --runtime io.containerd.urunc.v2 harbor.nbfc.io/nubificus/urunc/nginx-qemu-unikraft-initrd:latest
```

///

/// tab | nerdctl

```bash
sudo nerdctl run -d --runtime io.containerd.urunc.v2 harbor.nbfc.io/nubificus/urunc/nginx-qemu-unikraft-initrd:latest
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
![A client runs a container with Docker, nerdctl or Kubernetes. On the host, containerd pulls the image from a registry and starts the urunc shim, which invokes urunc. For every container, urunc executes a monitor with the guest and the application. The pause container of a pod and the other containers that are not for urunc are handed over to runc.](assets/images/urunc-overview-light.svg#only-light)
![A client runs a container with Docker, nerdctl or Kubernetes. On the host, containerd pulls the image from a registry and starts the urunc shim, which invokes urunc. For every container, urunc executes a monitor with the guest and the application. The pause container of a pod and the other containers that are not for urunc are handed over to runc.](assets/images/urunc-overview-dark.svg#only-dark)
</figure>

## Use cases

<div class="grid cards use-cases" markdown>

-   :material-shield-lock-outline:{ .lg .middle } **Sandboxing**

    ---

    Run untrusted or multi-tenant code behind a VM boundary, with its own
    guest kernel per container and a confined monitor on the host.

    [:octicons-arrow-right-24: How it isolates](overview.md#a-confined-monitor)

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

    Up to 430 sandboxed pods on a Raspberry Pi 5 with 8 GB of RAM. `urunc`
    runs on x86_64 and aarch64.

    [:octicons-arrow-right-24: The benchmark](https://nubificus.co.uk/blog/runtime_benchmarking_rpi/)

</div>

## Why urunc

<div class="grid features" markdown>

-   :material-package-variant-closed:{ .lg .middle } **The VM is the container**

    ---

    The monitor is the process of the container, with no agent in the guest

    [:octicons-arrow-right-24: Learn more](overview.md#the-vm-is-the-container)

-   :material-docker:{ .lg .middle } **The same tools**

    ---

    OCI images and registries, with Docker, nerdctl, Kubernetes and Knative

    [:octicons-arrow-right-24: Learn more](overview.md#the-same-tools-and-workflows)

-   :material-tune-variant:{ .lg .middle } **Choice of guest and monitor**

    ---

    From MirageOS over Solo5 to Linux over Cloud-Hypervisor, per container

    [:octicons-arrow-right-24: See the platforms](supported-platforms.md)

-   :material-linux:{ .lg .middle } **Existing containers**

    ---

    Boot an existing container image on top of a minimal Linux kernel

    [:octicons-arrow-right-24: Try it](tutorials/existing-container-linux.md)

-   :material-shield-lock-outline:{ .lg .middle } **A confined monitor**

    ---

    Own namespaces and rootfs, no host libraries by default, non-root, seccomp

    [:octicons-arrow-right-24: Learn more](overview.md#a-confined-monitor)

-   :material-database-outline:{ .lg .middle } **Snapshots as guest storage**

    ---

    Attach the snapshot of the container directly to the guest

    [:octicons-arrow-right-24: Learn more](overview.md#the-containers-snapshot-as-the-rootfs-of-the-guest)

</div>

Not sure if it fits? Check [how it compares](overview.md#how-it-compares) with
other container runtimes and [when not to use
it](overview.md#when-not-to-use-urunc).

## Explore the documentation

<div class="grid cards links" markdown>

-   :material-kubernetes:{ .lg .middle } [**Kubernetes**](tutorials/How-to-urunc-on-k8s.md)

-   :material-package-variant:{ .lg .middle } [**Build an image**](package/index.md)

-   :material-cog-outline:{ .lg .middle } [**Configuration**](configuration.md)

-   :material-sitemap-outline:{ .lg .middle } [**How it works**](design/index.md)

-   :material-code-tags:{ .lg .middle } [**Developer guide**](developer-guide/index.md)

-   :material-account-group-outline:{ .lg .middle } [**Community**](community.md)

</div>

<hr>

<p align="center">
urunc is a <a href="https://cncf.io">Cloud Native Computing Foundation</a> sandbox project.
</p>

<p align="center">
<img src="assets/images/cncf-color.svg#only-light" width="400" alt="Cloud Native Computing Foundation"/>
<img src="assets/images/cncf-white.svg#only-dark" width="400" alt="Cloud Native Computing Foundation"/>
</p>
