# Get started

We can try out `urunc` in a few minutes on a single host, or install it in an
existing Kubernetes cluster:

<div class="grid cards trio" markdown>

-   :material-docker:{ .lg .middle } **Docker**

    ---

    The fastest way to try out `urunc`.

    [:octicons-arrow-right-24: Use Docker](../quickstart.md#using-docker)

-   :material-console:{ .lg .middle } **containerd and nerdctl**

    ---

    Use the snapshot of the container as the storage of the guest.

    [:octicons-arrow-right-24: Use nerdctl](../quickstart.md#using-containerd-and-nerdctl)

-   :material-kubernetes:{ .lg .middle } **Kubernetes**

    ---

    Install `urunc` in the nodes with `urunc-deploy`.

    [:octicons-arrow-right-24: Use urunc-deploy](../tutorials/How-to-urunc-on-k8s.md#urunc-deploy)

</div>

<figure markdown>
[![A terminal that runs NGINX with Docker and urunc, sends a request to it and shows that the process of the container is Firecracker](../assets/images/urunc-docker.gif){ loading=lazy width=1120 height=600 }](../assets/images/urunc-docker.gif)
<figcaption>NGINX as a Unikraft unikernel over Firecracker, with Docker</figcaption>
</figure>

???+ example "The commands of the recording"

    ```bash
    docker run -d --name nginx --runtime io.containerd.urunc.v2 \
        harbor.nbfc.io/nubificus/urunc/nginx-firecracker-unikraft-initrd:latest
    docker ps --format "table {{.Names}}\t{{.Status}}"
    docker inspect nginx | grep IPAddress
    curl 172.17.0.2
    pgrep -a firecracker
    ```

For a full setup, with all the supported monitors, please follow the
[installation](../installation.md) guide. The [sample
images](../Sample-images.md) are ready to run and cover all the supported guests.
