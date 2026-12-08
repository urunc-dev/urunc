# Benchmarks

This page collects measurements of `urunc`, along with the setup and the
method, so that anyone can reproduce them. They come from small experiments on
a single host each, so they show trends rather than exact figures.

## Time to the first response

How long does it take from `nerdctl run` until the application answers? We
measured that for the same applications with `runc`, with `urunc` over several
guests and sandbox monitors, and with gVisor and Kata Containers.

<figure markdown>
[![Median time until NGINX answers, as a multiple of the runc time: runc 410 ms, urunc with Linux on Firecracker 440 ms (1.07), gVisor on the KVM platform 447 ms (1.09), urunc with Unikraft on Firecracker 457 ms (1.11), urunc with Linux on Cloud Hypervisor 510 ms (1.24), Kata Containers with Cloud Hypervisor 1582 ms (3.86). Each bar, except the one of Kata Containers, is split into containerd, CNI and the shim, the create and start commands of the runtime, and the boot until the first answer.](assets/images/urunc-boot-light.svg#only-light){ width="736" height="470" loading="lazy" }](assets/images/urunc-boot-light.svg){ .only-wide }
[![Median time until NGINX answers, as a multiple of the runc time: runc 410 ms, urunc with Linux on Firecracker 440 ms (1.07), gVisor on the KVM platform 447 ms (1.09), urunc with Unikraft on Firecracker 457 ms (1.11), urunc with Linux on Cloud Hypervisor 510 ms (1.24), Kata Containers with Cloud Hypervisor 1582 ms (3.86). Each bar, except the one of Kata Containers, is split into containerd, CNI and the shim, the create and start commands of the runtime, and the boot until the first answer.](assets/images/urunc-boot-dark.svg#only-dark){ width="736" height="470" loading="lazy" }](assets/images/urunc-boot-dark.svg){ .only-wide }
[![Median time until NGINX answers, as a multiple of the runc time: runc 410 ms, urunc with Linux on Firecracker 440 ms (1.07), gVisor on the KVM platform 447 ms (1.09), urunc with Unikraft on Firecracker 457 ms (1.11), urunc with Linux on Cloud Hypervisor 510 ms (1.24), Kata Containers with Cloud Hypervisor 1582 ms (3.86). Each bar, except the one of Kata Containers, is split into containerd, CNI and the shim, the create and start commands of the runtime, and the boot until the first answer.](assets/images/urunc-boot-narrow-light.svg#only-light){ width="360" height="590" loading="lazy" }](assets/images/urunc-boot-narrow-light.svg){ .only-narrow }
[![Median time until NGINX answers, as a multiple of the runc time: runc 410 ms, urunc with Linux on Firecracker 440 ms (1.07), gVisor on the KVM platform 447 ms (1.09), urunc with Unikraft on Firecracker 457 ms (1.11), urunc with Linux on Cloud Hypervisor 510 ms (1.24), Kata Containers with Cloud Hypervisor 1582 ms (3.86). Each bar, except the one of Kata Containers, is split into containerd, CNI and the shim, the create and start commands of the runtime, and the boot until the first answer.](assets/images/urunc-boot-narrow-dark.svg#only-dark){ width="360" height="590" loading="lazy" }](assets/images/urunc-boot-narrow-dark.svg){ .only-narrow }
<figcaption>Time from nerdctl run to the first HTTP answer, as a multiple of the runc time</figcaption>
</figure>

With a minimal Linux guest on Firecracker, `urunc` answers 30 ms after `runc`.
gVisor on its KVM platform answers 37 ms after `runc`. Kata Containers takes
about 1.2 s more with the guest of its release, which starts systemd before the
Kata agent. Its bar is cut at 1.5 times the `runc` time, and it has no
breakdown, since Kata Containers does not run an OCI runtime binary. The rest of this section has the
details.

### Setup

| | |
|---|---|
| Host | Intel NUC8 (Core i3-8109U, 4 threads, 15 GB of RAM), bare metal |
| OS | Ubuntu 24.04.5, Linux 6.8.0-147, `powersave` CPU governor |
| Container stack | containerd 2.4.2, nerdctl 2.4.2, runc 1.5.2, CNI bridge network |
| `urunc` | 0.8.1, with a change that keeps the boot files of initrd guests in memory (not merged yet) |
| Sandbox monitors | Firecracker 1.7.0, QEMU 10.1.1, Cloud Hypervisor 50.0, Solo5 0.12.1 |
| gVisor | release-20261130.0 |
| Kata Containers | 4.4.0, with runtime-rs and the Cloud Hypervisor of the release |

### Method

For every image, we started a container with `nerdctl run -d` and a fixed IP.
Right after that, we polled the application every 5 ms until it answered: an
HTTP request for NGINX, or a `PING` for Redis. The time covers `nerdctl` and
CNI as well, the same for `runc` and `urunc`. Every image ran 10 times, in two
rounds of 5 runs, after pulling it once. The rounds go through all the images
in turn, so a slow period of the host does not hit a single image. During the
run, `runc` and `runsc` ran through a wrapper that logged their calls, and
`urunc` recorded its [timestamps](developer-guide/timestamps.md), as in [Where
the time goes](#where-the-time-goes).

The host resolves the IP of the container with ARP. If the probe asks before
the network of the guest is up, the resolution fails and the host retries only
after `retrans_time`, which is 1 s by default. That would add up to a second to
every guest that is not ready at the first try. Therefore, we set
`net.ipv4.neigh.nerdctl0.retrans_time_ms` to 10 and flushed the neighbor entry
of the IP before every run. A client that polls a fresh container early sees
the same delay, unless it does the same.

The NGINX images with a Linux guest pack `nginx:alpine`, or the smaller
`nginx:alpine-slim`, with [urunit](https://github.com/nubificus/urunit) and the
[minimal kernel](tutorials/existing-container-linux.md#building-a-minimal-kernel).
The only exception is the Cloud Hypervisor row, which uses the image and the
`generic` kernel of [guest-images](https://github.com/urunc-dev/guest-images).

gVisor and Kata Containers ran from their release artifacts, with a few
changes:

- **gVisor:** `nerdctl` runs `runsc` through the runc shim of containerd, with
  `--runtime /usr/local/bin/runsc`. Docker runs gVisor the same way. The gVisor
  shim, `containerd-shim-runsc-v1`, waited 5 s for every container with
  containerd 2.4. For the KVM platform, `/usr/local/bin/runsc-kvm` is a
  two-line script that runs `runsc --platform=kvm`.
- **Kata Containers:** we used the Cloud Hypervisor configuration of the
  release, with its initrd instead of its image. That was the fastest of the
  shipped options in our tests. With QEMU and the default image, the first
  answer came after about 3 s. Both guests start systemd, which then starts the
  Kata agent. Kata did not release the IP of a removed container, so the script
  releases it.

### Results

Median of 10 runs, along with the range from the fastest to the slowest run.
For `urunc`, the setup lists the guest, the sandbox monitor and the root
filesystem. The images pack `nginx:alpine`, or `nginx:alpine-slim` for the slim
image.

<div class="table-nowrap" markdown>

**NGINX**

| Runtime | Setup | Median | Range | vs `runc` |
|---|---|---:|---:|---:|
| `runc` | `nginx:alpine` | 410 ms | 377–470 ms | 1.00 |
| `runc` | `nginx:alpine-slim` | 426 ms | 395–497 ms | 1.04 |
| gVisor | KVM platform | 447 ms | 420–522 ms | 1.09 |
| gVisor | systrap platform | 512 ms | 488–557 ms | 1.25 |
| Kata Containers | Cloud Hypervisor, initrd | 1582 ms | 1520–1658 ms | 3.86 |
| `urunc` | Linux on Firecracker, initrd (slim image) | 440 ms | 414–460 ms | 1.07 |
| `urunc` | Unikraft on Firecracker, initrd | 457 ms | 440–511 ms | 1.11 |
| `urunc` | Linux on Cloud Hypervisor, virtiofs | 510 ms | 462–1338 ms | 1.24 |
| `urunc` | Linux on QEMU, initrd | 524 ms | 497–751 ms | 1.28 |
| `urunc` | Linux on QEMU, virtiofs | 533 ms | 504–597 ms | 1.30 |
| `urunc` | Linux on Firecracker, initrd | 560 ms | 527–569 ms | 1.36 |
| `urunc` | Linux on Firecracker, devmapper | 622 ms | 578–759 ms | 1.51 |
| `urunc` | Unikraft on QEMU, initrd | 971 ms | 965–1000 ms | 2.37 |

**Redis**

| Runtime | Setup | Median | Range | vs `runc` |
|---|---|---:|---:|---:|
| `runc` | `redis:alpine` | 420 ms | 397–478 ms | 1.00 |
| `urunc` | Rumprun on Solo5-spt, devmapper | 593 ms | 546–676 ms | 1.41 |
| `urunc` | Rumprun on Solo5-hvt, devmapper | 616 ms | 573–693 ms | 1.47 |

</div>

A Linux guest with NGINX answers over Firecracker 30 ms later than the same
application with `runc`. A Unikraft guest over Firecracker takes 47 ms more. A
few runs took much longer than the rest, e.g. one run of the Linux guest over
Cloud Hypervisor took 1.3 s, which is why we compare the medians.

### Where the time goes

To see where each runtime spends its time, `runc` and `runsc` ran through a
wrapper that logged their calls, and `urunc` recorded its
[timestamps](developer-guide/timestamps.md). Kata Containers does not run an
OCI runtime binary, so it is not part of this table. The phases are:

- **To create:** from `nerdctl run` until containerd asks the runtime to create
  the container. That covers the snapshot of the image, CNI and the shim.
- **Create:** the `create` command of the runtime. `urunc` prepares the root
  filesystem of the guest and the network of the sandbox here.
- **Start:** from the `start` command until the runtime executes the
  application, or the sandbox monitor for `urunc`.
- **To answer:** from there until the application answers. For `urunc`, this
  includes the boot of the guest.

<div class="table-nowrap" markdown>

| Runtime | Setup | To create | Create | Start | To answer |
|---|---|---:|---:|---:|---:|
| `runc` | `nginx:alpine` | 178 ms | 190 ms | 6 ms | 39 ms |
| gVisor | KVM platform | 171 ms | 168 ms | 18 ms | 77 ms |
| gVisor | systrap platform | 177 ms | 165 ms | 18 ms | 149 ms |
| `urunc` | Linux on Firecracker, initrd (slim image) | 184 ms | 148 ms | 3 ms | 105 ms |
| `urunc` | Linux on Firecracker, initrd | 185 ms | 172 ms | 3 ms | 196 ms |
| `urunc` | Linux on Firecracker, devmapper | 314 ms | 187 ms | 3 ms | 111 ms |
| `urunc` | Unikraft on Firecracker, initrd | 168 ms | 139 ms | 3 ms | 146 ms |
| `urunc` | Linux on Cloud Hypervisor, virtiofs | 190 ms | 148 ms | 4 ms | 166 ms |
| `urunc` | Linux on QEMU, virtiofs | 189 ms | 138 ms | 4 ms | 202 ms |
| `urunc` | Unikraft on QEMU, initrd | 167 ms | 139 ms | 3 ms | 660 ms |

</div>

Every row is the median of each phase, so the phases do not add up exactly to
the totals above. A few things stand out:

- `urunc` spends less time than `runc` in the `create` command, about 140 ms
  to 150 ms instead of 190 ms. gVisor boots its sandbox in `create`, and it
  takes about 170 ms.
- The boot of a guest is what makes `urunc` slower. With the slim image, the
  minimal kernel and an initrd, it takes about 100 ms on Firecracker.
- The size of the initrd matters. The slim image packs an initrd of about
  13 MiB, while `nginx:alpine` needs about 60 MiB, which takes about 100 ms
  more to load.
- devmapper adds more than 100 ms to the snapshot of the image, before `urunc`
  even starts.
- The blockfile snapshotter of containerd took 565 ms with Firecracker. It
  needs a change in `urunc` as well, so it is not in the table above.

[% raw %]

??? example "The benchmark script"

    ```bash
    #!/bin/bash
    #
    # Measure the time from `nerdctl run` until the application answers.
    #
    # Every image runs 5 times per round. The rounds go through all the images
    # in turn, so a slow period of the host does not hit a single image.

    IP=10.4.0.50
    ROUNDS=2
    RUNS=5

    URUNC=io.containerd.urunc.v2
    KATA=io.containerd.kata.v2
    H=harbor.nbfc.io/nubificus/urunc
    G=ghcr.io/urunc-dev/guest-images

    # Retry ARP every 10 ms instead of every second (see Method).
    sudo sysctl -w net.ipv4.neigh.nerdctl0.retrans_time_ms=10

    now() {
        echo $(( $(date +%s%N) / 1000000 ))
    }

    wait_for_http() {
        until curl -s -o /dev/null -m 0.2 http://$IP/; do
            sleep 0.005
        done
    }

    wait_for_redis() {
        until redis-cli -h $IP ping > /dev/null 2>&1; do
            sleep 0.005
        done
    }

    remove_container() {
        # gVisor needs a second try: the first one only stops the sandbox.
        sudo nerdctl rm -f bench > /dev/null 2>&1
        sudo nerdctl rm -f bench > /dev/null 2>&1
        # Kata does not release the IP of the container, so we release it here.
        sudo rm -f /var/lib/cni/networks/bridge/$IP
    }

    measure() {
        name=$1
        probe=$2
        shift 2

        for i in $(seq $RUNS); do
            remove_container
            sudo ip neigh flush to $IP
            sleep 1

            start=$(now)
            id=$(sudo nerdctl run -d --name bench --ip $IP "$@")
            $probe
            end=$(now)

            echo "$name $((end - start)) $start $id"
        done

        remove_container
    }

    for round in $(seq $ROUNDS); do
        # NGINX
        measure runc wait_for_http nginx:alpine
        measure runc-slim wait_for_http nginx:alpine-slim
        measure gvisor wait_for_http --runtime /usr/local/bin/runsc nginx:alpine
        measure gvisor-kvm wait_for_http --runtime /usr/local/bin/runsc-kvm nginx:alpine
        measure kata wait_for_http --runtime $KATA nginx:alpine

        # urunc, with images that we built with bunny (see Method)
        measure urunc-linux-fc-initrd-slim wait_for_http --runtime $URUNC \
            exp/nginx-slim-minimal-firecracker-initrd:v2
        measure urunc-linux-fc-initrd wait_for_http --runtime $URUNC \
            exp/nginx-minimal-firecracker-initrd:v2
        measure urunc-linux-fc-devmapper wait_for_http --runtime $URUNC \
            --snapshotter devmapper exp/nginx-minimal-firecracker-raw:v2
        measure urunc-linux-qemu-virtiofs wait_for_http --runtime $URUNC \
            exp/nginx-minimal-qemu-raw:v2
        measure urunc-linux-qemu-initrd wait_for_http --runtime $URUNC \
            exp/nginx-minimal-qemu-initrd:v2

        # urunc, with published images
        measure urunc-linux-clh-virtiofs wait_for_http --runtime $URUNC \
            $G/nginx-linux-cloud-hypervisor-raw:latest
        measure urunc-unikraft-fc wait_for_http --runtime $URUNC \
            $H/nginx-firecracker-unikraft-initrd:latest
        measure urunc-unikraft-qemu wait_for_http --runtime $URUNC \
            $H/nginx-qemu-unikraft-initrd:latest

        # Redis
        measure runc-redis wait_for_redis redis:alpine
        measure urunc-rumprun-spt wait_for_redis --runtime $URUNC \
            --snapshotter devmapper $H/redis-spt-rumprun-raw:latest
        measure urunc-rumprun-hvt wait_for_redis --runtime $URUNC \
            --snapshotter devmapper $H/redis-hvt-rumprun-raw:latest
    done

    sudo sysctl -w net.ipv4.neigh.nerdctl0.retrans_time_ms=1000
    ```

[% endraw %]

### Linux guests

The minimal kernel is the result of a few experiments with the boot of a Linux
guest:

- **Console:** the `generic` kernel prints only warnings and errors on the
  console by default. Hence, `quiet` or no console at all made no measurable
  difference. A kernel that prints every message, which is the default of
  `tinyconfig`, was about 400 ms slower, since every character goes through the
  emulated serial port.
- **PS/2 devices:** probing for a PS/2 mouse took about 400 ms. The minimal
  kernel leaves out the virtual terminal and the PS/2 keyboard and mouse.
- **Root filesystem:** an initrd is the fastest option on Firecracker, as long
  as the image is small. Without the change in `urunc` above, the overlay
  snapshotter copied the whole initrd before every boot, which added about
  50 ms for the slim image and more than 150 ms for `nginx:alpine`.

## Density on a Raspberry Pi

In a [separate
experiment](https://nubificus.co.uk/blog/runtime_benchmarking_rpi/), a
Raspberry Pi 5 with 8 GB of RAM and K3s ran up to 265 pods with Unikraft guests
over QEMU and up to 430 pods with Rumprun guests over Solo5-spt. Each pod
served a small HTTP server.
