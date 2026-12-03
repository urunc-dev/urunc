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
| Sandbox monitors | Firecracker 1.7.0, Qemu 10.1.1, Cloud Hypervisor 50.0, Solo5 0.12.1 |

### Method

For every image, we started a container with `nerdctl run -d` and a fixed IP.
Right after that, we polled the application every 5 ms until it answered: an
HTTP request for Nginx, or a `PING` for Redis. The time covers `nerdctl` and
CNI as well, the same for `runc` and `urunc`. Every image ran 10 times, after
pulling it once.

### Results

Median of 10 runs, along with the fastest and the slowest one:

| Application | Runtime | Guest | Sandbox monitor | Median | Min | Max |
|---|---|---|---|---:|---:|---:|
| Nginx | `runc` | | | 421 ms | 383 ms | 489 ms |
| Nginx | `urunc` | Unikraft | Firecracker | 462 ms | 450 ms | 562 ms |
| Nginx | `urunc` | Unikraft | Qemu | 984 ms | 955 ms | 1007 ms |
| Nginx | `urunc` | Linux | Qemu | 1392 ms | 1356 ms | 1512 ms |
| Nginx | `urunc` | Linux | Cloud Hypervisor | 1394 ms | 1350 ms | 2236 ms |
| Redis | `runc` | | | 417 ms | 391 ms | 470 ms |
| Redis | `urunc` | Rumprun | Solo5-spt | 620 ms | 569 ms | 658 ms |
| Redis | `urunc` | Rumprun | Solo5-hvt | 628 ms | 575 ms | 656 ms |
| Redis | `urunc` | Linux | Firecracker | 1471 ms | 1332 ms | 2414 ms |

An Nginx guest over Firecracker answers 1.1 times later than the same
application with `runc`. Guests with a Linux kernel take about a second more,
most probably because Linux boots and runs [urunit](https://github.com/nubificus/urunit) before
the application starts.

[% raw %]

??? example "The benchmark script"

    ```bash
    #!/bin/bash
    # Time from `nerdctl run -d` to the first answer of the application, N runs
    # per image. The container gets a fixed IP, so no inspect call adds time.
    set -uo pipefail
    N=${N:-10}; IP=10.4.0.50; U=io.containerd.urunc.v2
    now(){ date +%s%N; }
    http(){ [[ $(curl -s -m 0.25 -o /dev/null -w '%{http_code}' http://$IP/ 2>/dev/null) =~ ^[23] ]]; }
    redis(){ timeout 0.25 bash -c "exec 3<>/dev/tcp/$IP/6379; printf 'PING\r\n' >&3; read -r -t 0.25 l <&3; [[ \$l == +PONG* ]]" 2>/dev/null; }
    bench(){ local name=$1 rt=$2 img=$3 probe=$4 snap=$5 i t0 t1 ok
      sudo nerdctl pull -q --snapshotter $snap $img >/dev/null 2>&1
      for i in $(seq 1 $N); do
        sudo nerdctl rm -f bench >/dev/null 2>&1; sleep 1
        t0=$(now); ok=1
        sudo nerdctl run -d --name bench --ip $IP --snapshotter $snap ${rt:+--runtime $rt} $img >/dev/null 2>&1 || { echo "$name FAIL-run"; continue; }
        until $probe; do (( ($(now)-t0)/1000000 > 30000 )) && { ok=0; break; }; sleep 0.005; done
        t1=$(now); [[ $ok == 1 ]] && echo "$name $(( (t1-t0)/1000000 ))" || echo "$name FAIL-timeout"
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
    echo BENCH-DONE
    ```

[% endraw %]

## Density on a Raspberry Pi

In a [separate
experiment](https://nubificus.co.uk/blog/runtime_benchmarking_rpi/), a
Raspberry Pi 5 with 8 GB of RAM and K3s ran up to 265 pods with Unikraft guests
over Qemu and up to 430 pods with Rumprun guests over Solo5-spt. Each pod
served a small HTTP server.
