# Benchmarks

This page collects measurements of `urunc`, along with the setup and the
method, so that anyone can reproduce them. They come from small experiments on
a single host each, so they show trends rather than exact figures.

## Time to the first response

How long does it take from `nerdctl run` until the application answers? We
measured that for the same applications with `runc` and with `urunc`, over
several guests and sandbox monitors.

### Setup

| | |
|---|---|
| Host | Intel NUC8 (Core i3-8109U, 4 threads, 15 GB of RAM), bare metal |
| OS | Ubuntu 24.04.5, Linux 6.8.0-147, `powersave` CPU governor |
| Container stack | containerd 2.4.2, nerdctl 2.4.2, runc 1.5.2, CNI bridge network |
| `urunc` | 0.8.1-c3f8e6b (nightly) |
| Sandbox monitors | Firecracker 1.7.0, QEMU 10.1.1, Cloud Hypervisor 50.0, Solo5 0.12.1 |

### Method

For every image, we started a container with `nerdctl run -d` and a fixed IP.
Right after that, we polled the application every 5 ms until it answered: an
HTTP request for NGINX, or a `PING` for Redis. The time covers `nerdctl` and
CNI as well, the same for `runc` and `urunc`. Every image ran 10 times, after
pulling it once.

The host resolves the IP of the container with ARP. If the probe asks before
the network of the guest is up, the resolution fails and the host retries only
after `retrans_time`, which is 1 s by default. That would add up to a second to
every guest that is not ready at the first try. Therefore, we set
`net.ipv4.neigh.nerdctl0.retrans_time_ms` to 10 and flushed the neighbor entry
of the IP before every run. A client that polls a fresh container early sees
the same delay, unless it does the same.

### Results

Median of 10 runs, along with the fastest and the slowest one:

| Application | Runtime | Guest | Sandbox monitor | Median | Min | Max |
|---|---|---|---|---:|---:|---:|
| NGINX | `runc` | | | 402 ms | 385 ms | 433 ms |
| NGINX | `urunc` | Unikraft | Firecracker | 460 ms | 438 ms | 1333 ms |
| NGINX | `urunc` | Linux | Cloud Hypervisor | 492 ms | 453 ms | 669 ms |
| NGINX | `urunc` | Linux, minimal kernel | QEMU | 514 ms | 491 ms | 1488 ms |
| NGINX | `urunc` | Linux | QEMU | 606 ms | 598 ms | 740 ms |
| NGINX | `urunc` | Unikraft | QEMU | 954 ms | 941 ms | 1099 ms |
| Redis | `runc` | | | 400 ms | 390 ms | 437 ms |
| Redis | `urunc` | Rumprun | Solo5-spt | 584 ms | 527 ms | 692 ms |
| Redis | `urunc` | Rumprun | Solo5-hvt | 633 ms | 608 ms | 813 ms |
| Redis | `urunc` | Linux | Firecracker | 976 ms | 912 ms | 5212 ms |

An NGINX guest over Firecracker answers 1.1 times later than the same
application with `runc`. The Linux guests use the `generic` kernel of
[guest-images](https://github.com/urunc-dev/guest-images), except for the row
with the [minimal kernel](tutorials/existing-container-linux.md#building-a-minimal-kernel).

[% raw %]

??? example "The benchmark script"

    ```bash
    #!/bin/bash
    # Same as bench.sh, with ARP retransmissions every 10 ms on the bridge and the
    # neighbor entry flushed before every run, so the probe does not wait for ARP.
    set -uo pipefail
    N=${N:-7}; IP=10.4.0.50; U=io.containerd.urunc.v2; BR=nerdctl0
    OLD=$(cat /proc/sys/net/ipv4/neigh/$BR/retrans_time_ms)
    sudo sysctl -qw net.ipv4.neigh.$BR.retrans_time_ms=10
    now(){ date +%s%N; }
    http(){ [[ $(curl -s -m 0.25 -o /dev/null -w '%{http_code}' http://$IP/ 2>/dev/null) =~ ^[23] ]]; }
    redis(){ timeout 0.25 bash -c "exec 3<>/dev/tcp/$IP/6379; printf 'PING\r\n' >&3; read -r -t 0.25 l <&3; [[ \$l == +PONG* ]]" 2>/dev/null; }
    bench(){ local name=$1 rt=$2 img=$3 probe=$4 snap=$5 i t0 ok
      for i in $(seq 1 $N); do
        sudo nerdctl rm -f bench >/dev/null 2>&1; sleep 1; sudo ip neigh flush to $IP 2>/dev/null
        t0=$(now); ok=1
        sudo nerdctl run -d --name bench --ip $IP --snapshotter $snap ${rt:+--runtime $rt} $img >/dev/null 2>&1 || { echo "$name FAIL-run"; continue; }
        until $probe; do (( ($(now)-t0)/1000000 > 30000 )) && { ok=0; break; }; sleep 0.005; done
        [[ $ok == 1 ]] && echo "$name $(( ($(now)-t0)/1000000 ))" || echo "$name FAIL-timeout"
      done
      sudo nerdctl rm -f bench >/dev/null 2>&1
    }
    H=harbor.nbfc.io/nubificus/urunc; G=ghcr.io/urunc-dev/guest-images
    bench runc-nginx              ""  nginx:alpine                                http overlayfs
    bench unikraft-qemu-nginx     $U  $H/nginx-qemu-unikraft-initrd:latest        http overlayfs
    bench unikraft-fc-nginx       $U  $H/nginx-firecracker-unikraft-initrd:latest http overlayfs
    bench linux-qemu-nginx        $U  $G/nginx-linux-qemu-raw:latest              http overlayfs
    bench linux-clh-nginx         $U  $G/nginx-linux-cloud-hypervisor-raw:latest  http overlayfs
    bench runc-redis              ""  redis:alpine                                redis overlayfs
    bench rumprun-hvt-redis       $U  $H/redis-hvt-rumprun-raw:latest             redis devmapper
    bench rumprun-spt-redis       $U  $H/redis-spt-rumprun-raw:latest             redis devmapper
    bench linux-fc-redis          $U  $G/redis-linux-firecracker-block:latest     redis overlayfs
    # nginx:alpine with urunit and the minimal kernel, built locally with bunny
    bench linux-min-qemu-nginx $U exp/nginx-minimal-qemu-raw:v2 http overlayfs
    sudo sysctl -qw net.ipv4.neigh.$BR.retrans_time_ms=$OLD
    echo BENCH5-DONE
    ```

[% endraw %]

### Linux guests

To see where a Linux guest spends its time, we booted NGINX over the same
kernel with different console settings and root filesystems:

- **Console:** the `generic` kernel prints only warnings and errors on the
  console by default. Hence, `quiet` or no console at all made no measurable
  difference. A kernel that prints every message, which is the default of
  `tinyconfig`, was about 400 ms slower, since every character goes through the
  emulated serial port.
- **PS/2 devices:** probing for a PS/2 mouse took about 400 ms. The minimal
  kernel leaves out the virtual terminal and the PS/2 keyboard and mouse.
- **Root filesystem:** over QEMU, virtiofs was the fastest, at 521 ms with the
  minimal kernel. A block device from devmapper took 675 ms, and an initrd of
  60 MiB took 701 ms. Over Firecracker, a block device took 641 ms and the
  initrd 716 ms.

## Density on a Raspberry Pi

In a [separate
experiment](https://nubificus.co.uk/blog/runtime_benchmarking_rpi/), a
Raspberry Pi 5 with 8 GB of RAM and K3s ran up to 265 pods with Unikraft guests
over QEMU and up to 430 pods with Rumprun guests over Solo5-spt. Each pod
served a small HTTP server.
