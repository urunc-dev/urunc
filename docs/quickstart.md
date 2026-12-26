# Quickstart

This document acts as a quickstart guide to showcase `urunc` features. Please
refer to the [installation guide](installation.md) for more detailed installation
instructions, or the [design](design/index.md) document for more
details regarding `urunc`'s architecture.

We can quickly set up `urunc` either with [Docker](https://docs.docker.com/engine/install/ubuntu/) or [containerd](https://github.com/containerd/containerd) and [nerdctl](https://github.com/containerd/nerdctl/).
We assume a vanilla Ubuntu 22.04 environment, although `urunc` is able to run
on a number of GNU/Linux distributions.

## Using Docker

The easiest and fastest way to try out `urunc` is with Docker.
Before doing so, please make sure that the host system satisfies the
following dependencies:

- [Docker](https://docs.docker.com/engine/install/ubuntu/)
- [QEMU](https://www.qemu.org/)
- `urunc` and `containerd-shim-urunc-v2` binaries.

### Install Docker

First, we need [Docker](https://docs.docker.com/engine/install/ubuntu/).

```bash
curl -fsSL https://get.docker.com -o get-docker.sh
sudo sh get-docker.sh
rm get-docker.sh
sudo groupadd docker # The group might already exist
sudo usermod -aG docker $USER
```

!!! note

    Please log out and log back in to the shell, in order to be able to use
    Docker without `sudo`.

### Install `urunc` from source

Then we need `urunc`:

```bash
sudo apt install -y git make
git clone https://github.com/urunc-dev/urunc.git
docker run --rm -ti -v $PWD/urunc:/urunc -w /urunc golang:[[ versions.go ]] bash -c "git config --global --add safe.directory /urunc && make"
sudo make -C urunc install
```

### A Docker example

We will try out a Unikraft unikernel over [QEMU](https://www.qemu.org/).

#### Install QEMU

Let's make sure that [QEMU](https://www.qemu.org/download/) is installed:

```bash
sudo apt install -y qemu-system
```

`urunc` creates a minimal execution environment for each monitor, which by
default contains no host libraries. However, since the QEMU package is
dynamically linked, it cannot start without its shared libraries. Therefore,
the host directories with QEMU's libraries need to be listed in the `host_libs`
field of [`urunc`'s configuration](configuration.md#monitor-fields).
Moreover, QEMU's data files (e.g. BIOS) need to be listed in the `data_files`
field. For example, on Debian and Ubuntu (x86_64), the following configuration
lists the data files of Unikraft and Linux guests and a coarse-grained
selection of host libraries:

```bash
sudo mkdir -p /etc/urunc
sudo tee -a /etc/urunc/config.toml > /dev/null <<'EOF'
[monitors.qemu]
data_files = ["/usr/share/seabios/bios-256k.bin",
              "/usr/share/qemu/kvmvapic.bin",
              "/usr/share/qemu/multiboot_dma.bin",
              "/usr/share/qemu/linuxboot_dma.bin",
              "/usr/lib/ipxe/qemu/efi-virtio.rom"]
host_libs = ["/lib", "/lib64", "/usr/lib"]
EOF
```

On arm64, leave out `/lib64`, which does not exist there, since every listed
path must exist on the host.

Please use a much more fine-grained list of libraries in production: the files
that `ldd` shows for QEMU. On Debian and Ubuntu (x86_64), the following command
prints them:

```bash
ldd /usr/bin/qemu-system-x86_64 | grep -o '/[^ ]*'
```

Every listed path is a mount at each container start, so a long list also makes
the containers start slower.

#### Run the unikernel

Now we are ready to run NGINX as a Unikraft unikernel using [Docker](https://docs.docker.com/engine/install/ubuntu/) and `urunc`:

```console
$ docker run --rm -d --runtime io.containerd.urunc.v2 \
    harbor.nbfc.io/nubificus/urunc/nginx-qemu-unikraft-initrd:latest
87929ac7cf3cc832c5fb9a4f1aaf0244fe6e78164953ba36f2924a9bd486f611
```

We can inspect the container and get its IP address:

```console
$ docker inspect 87929ac7cf3cc832c5fb9a4f1aaf0244fe6e78164953ba36f2924a9bd486f611 | grep IPAddress
                    "IPAddress": "172.17.0.2",
```

Finally, we can curl the NGINX server running inside Unikraft with:

```console
$ curl 172.17.0.2
<!DOCTYPE html>
<html>
<head>
  <title>Hello, world!</title>
</head>
<body>
  <h1>Hello, world!</h1>
  <p>Powered by <a href="http://unikraft.org">Unikraft</a>.</p>
</body>
</html>
```

## Using containerd and nerdctl

The second way to quickly start with `urunc` is to set up a high-level
container runtime (e.g. [containerd](https://github.com/containerd/containerd)) and using [nerdctl](https://github.com/containerd/nerdctl/).

<figure markdown>
[![A terminal that runs Redis with nerdctl and urunc, pings it and shows that the snapshot of the container is the block device of solo5-hvt](assets/images/urunc-nerdctl.gif){ loading=lazy width=1120 height=600 }](assets/images/urunc-nerdctl.gif)
<figcaption>Redis as a Rumprun unikernel over Solo5-hvt, with nerdctl and devmapper</figcaption>
</figure>

???+ example "The commands of the recording"

    ```bash
    sudo nerdctl run -d --name redis --snapshotter devmapper \
        --runtime io.containerd.urunc.v2 \
        harbor.nbfc.io/nubificus/urunc/redis-hvt-rumprun-raw:latest
    sudo nerdctl ps --format "{{.Names}}: {{.Status}}"
    sudo nerdctl inspect redis | grep IPAddress
    redis-cli -h 10.4.0.2 ping
    ps -C solo5-hvt -o args= | grep -o "\-\-block:[^ ]*"
    ```

### Install a high-level container runtime

The first step is to install [containerd](https://github.com/containerd/containerd) and
set up basic functionality (the `CNI` plugins and a snapshotter).

If a tool is already installed, skip to the next step.

#### Install and configure containerd

We will install [containerd](https://github.com/containerd/containerd) from the
package manager:

```bash
sudo apt install -y containerd
```

In this way we will also install `runc`, but not the necessary CNI plugins.
However, before proceeding to CNI plugins, we will generate the default
configuration for [containerd](https://github.com/containerd/containerd). An
existing configuration is kept as `config.toml.bak`, and older backups are
renamed to `config.toml.bak.~1~` and so on.

```bash
sudo mkdir -p /etc/containerd/
# There might be no configuration
sudo mv --backup=numbered /etc/containerd/config.toml /etc/containerd/config.toml.bak
sudo containerd config default | sudo tee /etc/containerd/config.toml
sudo systemctl restart containerd
```

#### Install CNI plugins

```bash
CNI_VERSION=[[ versions.cni_plugins ]]
CNI_ARCHIVE="cni-plugins-linux-$(dpkg --print-architecture)-v$CNI_VERSION.tgz"
release_url="https://github.com/containernetworking/plugins/releases/download/v$CNI_VERSION"
wget -qO $CNI_ARCHIVE $release_url/$CNI_ARCHIVE
sudo mkdir -p /opt/cni/bin
wget -qO- $release_url/$CNI_ARCHIVE.sha256 | sha256sum -c && \
  sudo tar --no-same-owner --no-overwrite-dir -C /opt/cni/bin -xzvf $CNI_ARCHIVE
rm -f $CNI_ARCHIVE
```

#### Set up the devmapper thinpool { #setup-thinpool-devmapper }

In order to pass the container's snapshot directly as a block device to the
unikernel, we need to set up the devmapper snapshotter. We can do that by first
creating a thinpool, using the respective
[scripts in `urunc`'s repo](https://github.com/urunc-dev/urunc/tree/main/script),
from the latest release.
The scripts use the `bc` and `dmsetup` tools:

```bash
sudo apt install -y bc dmsetup
URUNC_VERSION=$(curl -L -s -o /dev/null -w '%{url_effective}' "https://github.com/urunc-dev/urunc/releases/latest" | grep -oP "v\d+\.\d+\.\d+" | sed 's/v//')
wget -qO dm_create.sh https://raw.githubusercontent.com/urunc-dev/urunc/refs/tags/v$URUNC_VERSION/script/dm_create.sh
wget -qO dm_reload.sh https://raw.githubusercontent.com/urunc-dev/urunc/refs/tags/v$URUNC_VERSION/script/dm_reload.sh
sudo mkdir -p /usr/local/bin/scripts
sudo install -m 755 dm_create.sh /usr/local/bin/scripts/dm_create.sh
sudo install -m 755 dm_reload.sh /usr/local/bin/scripts/dm_reload.sh
rm dm_create.sh dm_reload.sh
sudo /usr/local/bin/scripts/dm_create.sh
```

!!! note

    The above instructions will create the thinpool, but in case of a reboot,
    we need to reload it by running the `dm_reload.sh` script. Otherwise,
    check the [installation guide for creating a service](installation.md#setting-and-configuring-devmapper).

Finally, we need to modify the
[containerd](https://github.com/containerd/containerd/tree/main) configuration
for the new devmapper snapshotter:

/// tab | containerd v2.x

[% raw %]
```bash
sudo sed -i "/\[plugins\.'io\.containerd\.snapshotter\.v1\.devmapper'\]/,/^$/d" /etc/containerd/config.toml
sudo tee -a /etc/containerd/config.toml > /dev/null <<'EOT'

# Customizations for devmapper

[plugins.'io.containerd.snapshotter.v1.devmapper']
  pool_name = "containerd-pool"
  root_path = "/var/lib/containerd/io.containerd.snapshotter.v1.devmapper"
  base_image_size = "10GB"
  discard_blocks = true
  fs_type = "ext2"

# Setting unpack_config replaces the default entry, so overlayfs must be listed too.
[[plugins.'io.containerd.transfer.v1.local'.unpack_config]]
  platform = "linux/amd64"
  snapshotter = "overlayfs"

[[plugins.'io.containerd.transfer.v1.local'.unpack_config]]
  platform = "linux/amd64"
  snapshotter = "devmapper"
EOT
sudo systemctl restart containerd
```
[% endraw %]

On arm64, use `linux/arm64` as the platform.

///

/// tab | containerd v1.x

```bash
sudo sed -i '/\[plugins\."io\.containerd\.snapshotter\.v1\.devmapper"\]/,/^$/d' /etc/containerd/config.toml
sudo tee -a /etc/containerd/config.toml > /dev/null <<'EOT'

# Customizations for devmapper

[plugins."io.containerd.snapshotter.v1.devmapper"]
  pool_name = "containerd-pool"
  root_path = "/var/lib/containerd/io.containerd.snapshotter.v1.devmapper"
  base_image_size = "10GB"
  discard_blocks = true
  fs_type = "ext2"
EOT
sudo systemctl restart containerd
```

///

Let's verify that the new snapshotter is properly configured:

```console
$ sudo ctr plugin ls | grep devmapper
io.containerd.snapshotter.v1              devmapper                linux/amd64    ok
```

### Install nerdctl

After installing [containerd](https://github.com/containerd/containerd) a nifty tool like [nerdctl](https://github.com/containerd/nerdctl/) is useful to get a realistic experience:

```bash
NERDCTL_VERSION=[[ versions.nerdctl ]]
NERDCTL_ARCHIVE="nerdctl-$NERDCTL_VERSION-linux-$(dpkg --print-architecture).tar.gz"
release_url="https://github.com/containerd/nerdctl/releases/download/v$NERDCTL_VERSION"
wget -qO $NERDCTL_ARCHIVE $release_url/$NERDCTL_ARCHIVE
wget -qO- $release_url/SHA256SUMS | grep " $NERDCTL_ARCHIVE\$" | sha256sum -c && \
  sudo tar --no-same-owner --no-overwrite-dir -C /usr/local/bin -xzvf $NERDCTL_ARCHIVE
rm -f $NERDCTL_ARCHIVE
```

### Install `urunc` from its latest release { #install-urunc-from-its-latest-release }

Last but not least, we will install `urunc`. We will use the
[latest release](https://github.com/urunc-dev/urunc/releases/latest), and `jq`
to read the SHA-256 checksums of its binaries from the GitHub API. First, we will
install the `urunc` binary:

```bash
sudo apt install -y jq
release_url="https://api.github.com/repos/urunc-dev/urunc/releases/latest"
URUNC_BINARY_FILENAME="urunc_static_$(dpkg --print-architecture)"
ASSET=$(wget -qO- "${release_url}" | jq -c --arg name "$URUNC_BINARY_FILENAME" '.assets[] | select(.name == $name)')
DIGEST=$(echo "${ASSET}" | jq -r .digest)
wget -qO $URUNC_BINARY_FILENAME "$(echo "${ASSET}" | jq -r .browser_download_url)"
echo "${DIGEST#sha256:}  $URUNC_BINARY_FILENAME" | sha256sum -c && \
  sudo install -m 755 $URUNC_BINARY_FILENAME /usr/local/bin/urunc
rm $URUNC_BINARY_FILENAME
```

Then, we will install the `containerd-shim-urunc-v2` binary:

```bash
release_url="https://api.github.com/repos/urunc-dev/urunc/releases/latest"
CONTAINERD_BINARY_FILENAME="containerd-shim-urunc-v2_static_$(dpkg --print-architecture)"
ASSET=$(wget -qO- "${release_url}" | jq -c --arg name "$CONTAINERD_BINARY_FILENAME" '.assets[] | select(.name == $name)')
DIGEST=$(echo "${ASSET}" | jq -r .digest)
wget -qO $CONTAINERD_BINARY_FILENAME "$(echo "${ASSET}" | jq -r .browser_download_url)"
echo "${DIGEST#sha256:}  $CONTAINERD_BINARY_FILENAME" | sha256sum -c && \
  sudo install -m 755 $CONTAINERD_BINARY_FILENAME /usr/local/bin/containerd-shim-urunc-v2
rm $CONTAINERD_BINARY_FILENAME
```

### A nerdctl-containerd example

We will try out a Rumprun unikernel running over Solo5-hvt with [nerdctl](https://github.com/containerd/nerdctl).

#### Install solo5

Let's install `solo5-hvt`:

```bash
sudo apt install -y make gcc pkg-config libseccomp-dev
git clone -b v[[ versions.solo5 ]] https://github.com/Solo5/solo5.git
cd solo5
./configure.sh && make -j$(nproc)
sudo cp tenders/hvt/solo5-hvt /usr/local/bin
```

Similarly to [QEMU](#install-qemu), the `solo5-hvt` built this way is
dynamically linked, so its shared libraries need to be listed in the `host_libs`
field of `urunc`'s configuration:

```bash
sudo mkdir -p /etc/urunc
sudo tee -a /etc/urunc/config.toml > /dev/null <<'EOF'
[monitors.hvt]
host_libs = ["/lib", "/lib64", "/usr/lib"]
EOF
```

As with QEMU, leave out `/lib64` on arm64.

If `/etc/urunc/config.toml` already has a `[monitors.hvt]` table, add
`host_libs` to it instead of appending a second one, since a table cannot be
defined twice in TOML.

#### Run the unikernel! { #run-the-unikernel_1 }

Now, let's run a Redis unikernel on top of Rumprun and solo5-hvt:

```bash
sudo nerdctl run -d --snapshotter devmapper --runtime io.containerd.urunc.v2 \
    harbor.nbfc.io/nubificus/urunc/redis-hvt-rumprun-raw:latest
```

We can inspect the running container to check its IP address:

```console
$ sudo nerdctl ps
CONTAINER ID    IMAGE                                                          COMMAND                   CREATED           STATUS    PORTS    NAMES
69d443cfceb1    harbor.nbfc.io/nubificus/urunc/redis-hvt-rumprun-raw:latest    "redis-server /data/…"    7 seconds ago     Up                 redis-hvt-rumprun-raw-69d44
$ sudo nerdctl inspect 69d443cfceb1 | grep IPAddress
            "IPAddress": "10.4.0.2",
                    "IPAddress": "10.4.0.2",
                    "IPAddress": "",
```

and we can interact with the Redis unikernel:

```console
$ telnet 10.4.0.2 6379
Trying 10.4.0.2...
Connected to 10.4.0.2.
Escape character is '^]'.
ping
+PONG
quit
+OK
Connection closed by foreign host.
```
