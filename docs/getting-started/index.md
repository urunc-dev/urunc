# Get started

We can try out `urunc` in a few minutes on a single host, or install it in an
existing Kubernetes cluster:

<div class="grid cards" markdown>

-   :material-docker:{ .lg .middle } **Docker**

    ---

    The fastest way to try out `urunc`

    [:octicons-arrow-right-24: Use Docker](../quickstart.md#using-docker)

-   :material-console:{ .lg .middle } **containerd and nerdctl**

    ---

    Use the snapshot of the container as the storage of the guest

    [:octicons-arrow-right-24: Use nerdctl](../quickstart.md#using-containerd-and-nerdctl)

-   :material-kubernetes:{ .lg .middle } **Kubernetes**

    ---

    Install `urunc` in the nodes with `urunc-deploy`

    [:octicons-arrow-right-24: Use urunc-deploy](../tutorials/How-to-urunc-on-k8s.md#urunc-deploy)

</div>

<figure markdown>
![A terminal that runs Nginx with Docker and urunc, sends a request to it and shows that the process of the container is Firecracker](../assets/images/urunc-docker.gif)
<figcaption>Nginx as a Unikraft unikernel over Firecracker, with Docker</figcaption>
</figure>

For a full setup, with all the supported monitors, please follow the
[installation](../installation.md) guide. The [sample
images](../Sample-images.md) are ready to run and cover all the supported guests.
