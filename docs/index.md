---
title: urunc
hide:
    - navigation
    - toc
---

<div class="hero" markdown>

# The container runtime for unikernels and minimal VMs

Package the application as a typical OCI image, run it with Docker or Kubernetes
and `urunc` gives every container its own VM or sandbox.
{ .hero-text }

[Get started](getting-started/index.md){ .md-button .md-button--primary }
[What is urunc?](overview.md){ .md-button }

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

## Why urunc

<div class="grid cards three" markdown>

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

<div class="grid cards three" markdown>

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
