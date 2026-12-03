# Benchmarks

This page collects measurements of `urunc`, along with the setup and the
method, so that anyone can reproduce them. They come from small experiments on
a single host each, so they show trends rather than exact figures.

## Time to the first response

How long does it take from `nerdctl run` until the application answers? We
measured that for the same applications with `runc` and with `urunc`, over
several guests and sandbox monitors.

<figure markdown>
![Median time until NGINX answers: runc 406 ms, urunc with Linux on Firecracker 431 ms, urunc with Unikraft on Firecracker 458 ms, urunc with Linux on Cloud Hypervisor 485 ms. Each bar is split into containerd, CNI and the shim, the create and start commands of the runtime, and the boot until the first answer.](assets/images/urunc-boot-light.svg#only-light)
![Median time until NGINX answers: runc 406 ms, urunc with Linux on Firecracker 431 ms, urunc with Unikraft on Firecracker 458 ms, urunc with Linux on Cloud Hypervisor 485 ms. Each bar is split into containerd, CNI and the shim, the create and start commands of the runtime, and the boot until the first answer.](assets/images/urunc-boot-dark.svg#only-dark)
<figcaption>Time from nerdctl run to the first HTTP answer, for runc and the fastest urunc setups</figcaption>
</figure>

The fastest `urunc` setups answer 25 ms to 80 ms later than `runc`. They spend
less time than `runc` to create the container, and more to boot the guest. The
rest of this section has the details.

### Setup

| | |
|---|---|
| Host | Intel NUC8 (Core i3-8109U, 4 threads, 15 GB of RAM), bare metal |
| OS | Ubuntu 24.04.5, Linux 6.8.0-147, `powersave` CPU governor |
| Container stack | containerd 2.4.2, nerdctl 2.4.2, runc 1.5.2, CNI bridge network |
| `urunc` | 0.8.1, with a change that keeps the boot files of initrd guests in memory (not merged yet) |
| Sandbox monitors | Firecracker 1.7.0, QEMU 10.1.1, Cloud Hypervisor 50.0, Solo5 0.12.1 |

### Method

For every image, we started a container with `nerdctl run -d` and a fixed IP.
Right after that, we polled the application every 5 ms until it answered: an
HTTP request for NGINX, or a `PING` for Redis. The time covers `nerdctl` and
CNI as well, the same for `runc` and `urunc`. Every image ran 10 times, in two
rounds of 5 runs, after pulling it once. The rounds go through all the images
in turn, so a slow period of the host does not hit a single image.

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

### Results

Median of 10 runs, along with the range from the fastest to the slowest run.
For `urunc`, the setup lists the guest, the sandbox monitor and the root
filesystem. The images pack `nginx:alpine`, or `nginx:alpine-slim` for the slim image.

<div class="table-nowrap" markdown>

**NGINX**

| Runtime | Setup | Median | Range | vs `runc` |
|---|---|---:|---:|---:|
| `runc` | `nginx:alpine` | 406 ms | 388–3901 ms | 1.00 |
| `runc` | `nginx:alpine-slim` | 413 ms | 385–2829 ms | 1.02 |
| `urunc` | Linux on Firecracker, initrd (slim image) | 431 ms | 408–525 ms | 1.06 |
| `urunc` | Unikraft on Firecracker, initrd | 458 ms | 441–471 ms | 1.13 |
| `urunc` | Linux on Cloud Hypervisor, virtiofs | 485 ms | 451–525 ms | 1.19 |
| `urunc` | Linux on QEMU, virtiofs | 509 ms | 494–562 ms | 1.25 |
| `urunc` | Linux on QEMU, initrd | 530 ms | 499–553 ms | 1.31 |
| `urunc` | Linux on Firecracker, initrd | 534 ms | 529–630 ms | 1.32 |
| `urunc` | Linux on Firecracker, devmapper | 605 ms | 581–700 ms | 1.49 |
| `urunc` | Unikraft on QEMU, initrd | 981 ms | 954–1013 ms | 2.42 |

**Redis**

| Runtime | Setup | Median | Range | vs `runc` |
|---|---|---:|---:|---:|
| `runc` | `redis:alpine` | 428 ms | 388–530 ms | 1.00 |
| `urunc` | Rumprun on Solo5-spt, devmapper | 605 ms | 577–644 ms | 1.41 |
| `urunc` | Rumprun on Solo5-hvt, devmapper | 633 ms | 574–700 ms | 1.48 |

</div>

A Linux guest with NGINX answers over Firecracker 25 ms later than the same
image with `runc`. A Unikraft guest over Firecracker takes 52 ms more. Four
runs of `runc` early in the first round took between 1.3 s and 3.9 s,
presumably because of background activity on the host. The medians do not
change without them.

### Where the time goes

To see where each runtime spends its time, `runc` ran through a wrapper that
logged its calls, and `urunc` recorded its
[timestamps](developer-guide/timestamps.md). The phases are:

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
| `runc` | `nginx:alpine` | 181 ms | 199 ms | 6 ms | 30 ms |
| `urunc` | Linux on Firecracker, initrd (slim image) | 166 ms | 149 ms | 3 ms | 104 ms |
| `urunc` | Linux on Firecracker, initrd | 160 ms | 173 ms | 3 ms | 200 ms |
| `urunc` | Linux on Firecracker, devmapper | 299 ms | 186 ms | 3 ms | 115 ms |
| `urunc` | Unikraft on Firecracker, initrd | 166 ms | 138 ms | 3 ms | 146 ms |
| `urunc` | Linux on Cloud Hypervisor, virtiofs | 179 ms | 136 ms | 4 ms | 155 ms |
| `urunc` | Linux on QEMU, virtiofs | 171 ms | 135 ms | 4 ms | 202 ms |
| `urunc` | Unikraft on QEMU, initrd | 163 ms | 144 ms | 3 ms | 667 ms |

</div>

Every row is the median of each phase, so the phases do not add up exactly to
the totals above. A few things stand out:

- `urunc` spends less time than `runc` in the `create` command, about 150 ms
  instead of 200 ms.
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
    # Consolidated benchmark: time from `nerdctl run -d` to the first answer, with
    # the phases of runc (through a logging wrapper) and urunc (its timestamps).
    set -uo pipefail
    R=${R:-2}; N=${N:-5}; IP=10.4.0.50; BR=nerdctl0; U=io.containerd.urunc.v2
    OLD=$(cat /proc/sys/net/ipv4/neigh/$BR/retrans_time_ms)
    sudo sysctl -qw net.ipv4.neigh.$BR.retrans_time_ms=10
    sudo mv /usr/local/bin/runc /usr/local/bin/runc.real
    printf '#!/bin/sh\necho "$(date +%%s%%N) begin $*" >> /tmp/f-runc.log\n/usr/local/bin/runc.real "$@"; rc=$?\necho "$(date +%%s%%N) end $*" >> /tmp/f-runc.log\nexit $rc\n' | sudo tee /usr/local/bin/runc >/dev/null; sudo chmod 755 /usr/local/bin/runc
    sudo cp /etc/urunc/config.toml /tmp/f-urunc-config.bak
    printf '\n[timestamps]\nenabled = true\ndestination = "/tmp/f-urunc.zlog"\n' | sudo tee -a /etc/urunc/config.toml >/dev/null
    sudo rm -f /tmp/f-urunc.zlog /tmp/f-runc.log /tmp/f-runs.txt; sudo touch /tmp/f-runc.log; sudo chmod 666 /tmp/f-runc.log
    http(){ [[ $(curl -s -m 0.25 -o /dev/null -w '%{http_code}' http://$IP/ 2>/dev/null) =~ ^[23] ]]; }
    redis(){ timeout 0.25 bash -c "exec 3<>/dev/tcp/$IP/6379; printf 'PING\r\n' >&3; read -r -t 0.25 l <&3; [[ \$l == +PONG* ]]" 2>/dev/null; }
    bench(){ local tag=$1 rt=$2 img=$3 probe=$4 snap=$5 i t0 id ok
      for i in $(seq 1 $N); do
        sudo nerdctl rm -f bench >/dev/null 2>&1
        for l in $(losetup -a | grep "(deleted)" | cut -d: -f1); do sudo losetup -d $l 2>/dev/null; done
        sleep 1; sudo ip neigh flush to $IP 2>/dev/null
        t0=$(date +%s%N); ok=1
        id=$(sudo nerdctl run -d --name bench --ip $IP --snapshotter $snap ${rt:+--runtime $rt} $img 2>/dev/null) || { echo "$tag FAIL-run" >> /tmp/f-runs.txt; continue; }
        until $probe; do (( ($(date +%s%N)-t0)/1000000 > 20000 )) && { ok=0; break; }; sleep 0.005; done
        [[ $ok == 1 ]] && echo "$tag $id $t0 $(date +%s%N)" >> /tmp/f-runs.txt || echo "$tag FAIL-timeout" >> /tmp/f-runs.txt
      done
    }
    H=harbor.nbfc.io/nubificus/urunc; G=ghcr.io/urunc-dev/guest-images; E=exp/nginx
    for r in $(seq 1 $R); do
    bench "runc|nginx:alpine"                    ""  nginx:alpine       http  overlayfs
    bench "runc|nginx:alpine-slim"               ""  nginx:alpine-slim  http  overlayfs
    bench "linux-fc|initrd|alpine-slim"          $U  $E-slim-minimal-firecracker-initrd:v2 http overlayfs
    bench "linux-fc|initrd|alpine"               $U  $E-minimal-firecracker-initrd:v2      http overlayfs
    bench "linux-fc|blockfile|alpine"            $U  $E-minimal-firecracker-raw:v2         http blockfile
    bench "linux-fc|devmapper|alpine"            $U  $E-minimal-firecracker-raw:v2         http devmapper
    bench "linux-qemu|virtiofs|alpine"           $U  $E-minimal-qemu-raw:v2                http overlayfs
    bench "linux-qemu|initrd|alpine"             $U  $E-minimal-qemu-initrd:v2             http overlayfs
    bench "linux-clh|virtiofs|alpine(generic)"   $U  $G/nginx-linux-cloud-hypervisor-raw:latest http overlayfs
    bench "unikraft-fc|initrd"                   $U  $H/nginx-firecracker-unikraft-initrd:latest http overlayfs
    bench "unikraft-qemu|initrd"                 $U  $H/nginx-qemu-unikraft-initrd:latest   http overlayfs
    bench "runc|redis:alpine"                    ""  redis:alpine       redis overlayfs
    bench "rumprun-spt|block"                    $U  $H/redis-spt-rumprun-raw:latest        redis devmapper
    bench "rumprun-hvt|block"                    $U  $H/redis-hvt-rumprun-raw:latest        redis devmapper
    done
    sudo nerdctl rm -f bench >/dev/null 2>&1
    for l in $(losetup -a | grep "(deleted)" | cut -d: -f1); do sudo losetup -d $l 2>/dev/null; done
    sudo mv /usr/local/bin/runc.real /usr/local/bin/runc
    sudo cp /tmp/f-urunc-config.bak /etc/urunc/config.toml
    sudo sysctl -qw net.ipv4.neigh.$BR.retrans_time_ms=$OLD
    echo FINAL-DONE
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
