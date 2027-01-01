# Installation

This document outlines the steps required to set up an environment for running
both standard containers and `urunc`-based ones. It also includes the
installation of all `urunc` supported VM/Sandbox monitors.

Although the instructions assume a vanilla Ubuntu 22.04 system, `urunc` is
compatible with a variety of Linux distributions.

The installation guide is split into three parts:

**1. Installation of common container tools and containerd configuration**

This step involves the installation and configuration of several essential components
for a fully functional and reliable container environment. Specifically:

- [runc](https://github.com/opencontainers/runc)
- [containerd](https://github.com/containerd/containerd/)
- [CNI plugins](https://github.com/containernetworking/plugins)
- [nerdctl](https://github.com/containerd/nerdctl)
- [devmapper](https://docs.docker.com/storage/storagedriver/device-mapper-driver/) and/or [blockfile](https://github.com/containerd/containerd/blob/main/docs/snapshotters/blockfile.md)

**2. Installation of all supported monitors and additional tools**

This step installs all currently supported monitors of `urunc`, along
with virtiofsd. Specifically:

- [solo5-{hvt|spt}](https://github.com/Solo5/solo5)
- [qemu](https://www.qemu.org/)
- [firecracker](https://github.com/firecracker-microvm/firecracker)
- [Cloud Hypervisor](https://github.com/cloud-hypervisor/cloud-hypervisor)
- [Hyperlight-unikraft](https://github.com/hyperlight-dev/hyperlight-unikraft)
- [hvi](https://github.com/brig-sh/hvi-vmm)
- [virtiofsd](https://virtio-fs.gitlab.io/)

**3. Installation and configuration of `urunc`**

The last step is the installation of `urunc` itself. This step also provides
information on how to build `urunc` from source using [Go
[[ versions.go ]]](https://go.dev/doc/install)

Let's go.

!!! note

    Some of these steps may override existing tools or services. Please make
    sure to keep backups of any critical configurations.

## Step 1: Install and configure containerd and its tools { #step-1-install-container-components-and-tools-and-containerd-configuration }

This section covers the installation of necessary container components and the
configuration of `containerd`. If a functioning container setup with the
required tools is already present, this step can be skipped.

### Install runc or any other generic low-level container runtime

In Kubernetes environments, `urunc` delegates the management of normal
containers (such as pause and sidecar containers) to a typical low-level
container runtime like `runc`, `crun`, `youki` etc.
For the runc installation, either [follow
the instructions in `runc`'s
repository](https://github.com/opencontainers/runc/tree/main#building) or
download the latest release with the following commands:

```bash
RUNC_VERSION=$(curl -L -s -o /dev/null -w '%{url_effective}' "https://github.com/opencontainers/runc/releases/latest" | grep -oP "v\d+\.\d+\.\d+" | sed 's/v//')
RUNC_BINARY_FILENAME="runc.$(dpkg --print-architecture)"
release_url="https://github.com/opencontainers/runc/releases/download/v$RUNC_VERSION"
wget -qO $RUNC_BINARY_FILENAME $release_url/$RUNC_BINARY_FILENAME
wget -qO- $release_url/runc.sha256sum | grep " $RUNC_BINARY_FILENAME\$" | sha256sum -c && \
  sudo install -m 755 $RUNC_BINARY_FILENAME /usr/local/sbin/runc
rm -f $RUNC_BINARY_FILENAME
```

### Install containerd

For the time being, `urunc` has been properly tested with
[containerd](https://github.com/containerd/containerd) as the high-level
container runtime. For installation methods or other information, please check
containerd's [Getting
Started](https://github.com/containerd/containerd/blob/main/docs/getting-started.md)
guide. The following commands download and install version
[[ versions.containerd ]], which the end-to-end tests of `urunc` use.

```bash
CONTAINERD_VERSION=[[ versions.containerd ]]
CONTAINERD_ARCHIVE="containerd-$CONTAINERD_VERSION-linux-$(dpkg --print-architecture).tar.gz"
release_url="https://github.com/containerd/containerd/releases/download/v$CONTAINERD_VERSION"
wget -qO $CONTAINERD_ARCHIVE $release_url/$CONTAINERD_ARCHIVE
wget -qO- $release_url/$CONTAINERD_ARCHIVE.sha256sum | sha256sum -c && \
  sudo tar --no-same-owner --no-overwrite-dir -C /usr/local -xzvf $CONTAINERD_ARCHIVE
rm -f $CONTAINERD_ARCHIVE
```

#### Install containerd service

To configure [containerd](https://github.com/containerd/containerd) to start
automatically on system boot, set up the corresponding [systemd](https://systemd.io/)
service:

```bash
CONTAINERD_VERSION=[[ versions.containerd ]]
wget -q https://raw.githubusercontent.com/containerd/containerd/v$CONTAINERD_VERSION/containerd.service
sudo rm -f /lib/systemd/system/containerd.service
sudo install -m 644 containerd.service /lib/systemd/system/containerd.service
rm containerd.service
sudo systemctl daemon-reload
sudo systemctl enable --now containerd
```

#### Install CNI plugins

For container networking the CNI plugins are necessary. The following commands
download and install in `/opt/cni/bin` version [[ versions.cni_plugins ]], which
the end-to-end tests of `urunc` use.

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

#### Configure containerd

In case `containerd`'s configuration is missing, the default one can be created
with the following commands. An existing configuration is kept as
`config.toml.bak`. If that file exists too, it is first renamed to
`config.toml.bak.~1~`, `config.toml.bak.~2~` and so on:

```bash
sudo mkdir -p /etc/containerd/
# There might be no existing configuration.
sudo mv --backup=numbered /etc/containerd/config.toml /etc/containerd/config.toml.bak
sudo containerd config default | sudo tee /etc/containerd/config.toml
sudo systemctl restart containerd
```

!!! tip

    To migrate containerd's configuration to a newer version, write it to a new
    file and then replace the old one:

    ```bash
    sudo containerd config migrate | sudo tee /etc/containerd/config.toml.new
    sudo mv /etc/containerd/config.toml.new /etc/containerd/config.toml
    ```

### Block-based snapshotters

`urunc` can leverage block-based snapshots to treat a container's snapshot as a
block device for a guest. Currently, `urunc` has been tested and verified with
[devmapper](https://github.com/containerd/containerd/blob/main/docs/snapshotters/devmapper.md)
and
[blockfile](https://github.com/containerd/containerd/blob/main/docs/snapshotters/blockfile.md).
Devmapper uses a thinpool for flexible management, while blockfile uses a
pre-allocated scratch file, though it lacks ext2 support and thus it is not
compatible with Rumprun unikernels.

#### Setting and configuring devmapper

To configure the devmapper thinpool, the `urunc` repository contains two helper scripts
under the [script
directory](https://github.com/urunc-dev/urunc/tree/main/script).
The first
([`dm_create.sh`](https://github.com/urunc-dev/urunc/tree/main/script/dm_create.sh))
creates a thinpool, while the second
([`dm_reload.sh`](https://github.com/urunc-dev/urunc/tree/main/script/dm_reload.sh))
reloads the thinpool that `dm_create.sh` has created.

!!! note

    The scripts use the `bc` and `dmsetup` tools, which need to be installed.

To install the scripts of the latest release:

```bash
URUNC_VERSION=$(curl -L -s -o /dev/null -w '%{url_effective}' "https://github.com/urunc-dev/urunc/releases/latest" | grep -oP "v\d+\.\d+\.\d+" | sed 's/v//')
git clone --depth 1 --branch v$URUNC_VERSION https://github.com/urunc-dev/urunc.git urunc-release
sudo mkdir -p /usr/local/bin/scripts
sudo mkdir -p /usr/local/lib/systemd/system/
sudo cp urunc-release/script/dm_create.sh /usr/local/bin/scripts/dm_create.sh
sudo cp urunc-release/script/dm_reload.sh /usr/local/bin/scripts/dm_reload.sh
sudo chmod 755 /usr/local/bin/scripts/dm_create.sh
sudo chmod 755 /usr/local/bin/scripts/dm_reload.sh
```

To create the thinpool:

```bash
sudo /usr/local/bin/scripts/dm_create.sh
```

The thinpool needs to be reloaded on reboots. On systemd-based systems, a service can automatically reload
the existing thinpool. The `urunc` repository contains
[such a
service](https://github.com/urunc-dev/urunc/tree/main/script/dm_reload.service):

```bash
sudo cp urunc-release/script/dm_reload.service /usr/local/lib/systemd/system/dm_reload.service
sudo chmod 644 /usr/local/lib/systemd/system/dm_reload.service
sudo chown root:root /usr/local/lib/systemd/system/dm_reload.service
sudo systemctl daemon-reload
sudo systemctl enable dm_reload.service
```

However, on systems without systemd, `dm_reload.sh` can be invoked directly at boot time through the
init system's equivalent mechanism or by running:

```bash
sudo /usr/local/bin/scripts/dm_reload.sh
```

Finally, update the containerd configuration for devmapper:

/// tab | containerd v2.x

Find and change or append the following lines:

```toml title="/etc/containerd/config.toml"
[plugins.'io.containerd.snapshotter.v1.devmapper']
  pool_name = "containerd-pool"
  root_path = "/var/lib/containerd/io.containerd.snapshotter.v1.devmapper"
  base_image_size = "10GB"
  discard_blocks = true
  fs_type = "ext2"
```

The transfer service also needs to be updated accordingly:

[% raw %]
```toml title="/etc/containerd/config.toml"
# Setting unpack_config replaces the default entry, so overlayfs must be listed too.
[[plugins.'io.containerd.transfer.v1.local'.unpack_config]]
  platform = "linux/amd64"
  snapshotter = "overlayfs"

[[plugins.'io.containerd.transfer.v1.local'.unpack_config]]
  platform = "linux/amd64"
  snapshotter = "devmapper"
```
[% endraw %]

///

/// tab | containerd v1.x

Find and change or append the following lines:

```toml title="/etc/containerd/config.toml"
[plugins."io.containerd.snapshotter.v1.devmapper"]
  pool_name = "containerd-pool"
  root_path = "/var/lib/containerd/io.containerd.snapshotter.v1.devmapper"
  base_image_size = "10GB"
  discard_blocks = true
  fs_type = "ext2"
```

///

After updating the configuration, containerd needs to restart:

```bash
sudo systemctl restart containerd
```

Verify that the devmapper snapshotter is properly configured with:

```console
$ sudo ctr plugin ls | grep devmapper
io.containerd.snapshotter.v1              devmapper                linux/amd64    ok
```

#### Setting and configuring blockfile

The first step of setting up `blockfile` is the creation of the
scratch file, which will be used by the snapshotter:

```bash
sudo mkdir -p /opt/containerd/blockfile
sudo dd if=/dev/zero of=/opt/containerd/blockfile/scratch bs=1M count=500
sudo mkfs.ext4 /opt/containerd/blockfile/scratch
sudo chown -R root:root /opt/containerd/blockfile
```

After the creation of the scratch file, update containerd's configuration
for the blockfile snapshotter:

/// tab | containerd v2.x

Find and change or append the following lines:

```toml title="/etc/containerd/config.toml"
[plugins.'io.containerd.snapshotter.v1.blockfile']
  fs_type = "ext4"
  mount_options = []
  recreate_scratch = true
  root_path = "/var/lib/containerd/io.containerd.snapshotter.v1.blockfile"
  scratch_file = "/opt/containerd/blockfile/scratch"
  supported_platforms = ["linux/amd64"]
```

The transfer service also needs to be updated accordingly:

[% raw %]
```toml title="/etc/containerd/config.toml"
# Setting unpack_config replaces the default entry, so overlayfs must be listed too.
[[plugins.'io.containerd.transfer.v1.local'.unpack_config]]
  platform = "linux/amd64"
  snapshotter = "overlayfs"

[[plugins.'io.containerd.transfer.v1.local'.unpack_config]]
  platform = "linux/amd64"
  snapshotter = "blockfile"
```
[% endraw %]

///

/// tab | containerd v1.x

Find and change or append the following lines:

```toml title="/etc/containerd/config.toml"
[plugins."io.containerd.snapshotter.v1.blockfile"]
  fs_type = "ext4"
  mount_options = []
  recreate_scratch = true
  root_path = "/var/lib/containerd/io.containerd.snapshotter.v1.blockfile"
  scratch_file = "/opt/containerd/blockfile/scratch"
  supported_platforms = ["linux/amd64"]
```

///

??? info "Blockfile configuration options"

    - `root_path`: Directory for storing block files (must be writable by containerd).
    - `fs_type`: Filesystem type for block files (supported: ext4).
    - `scratch_file`: The path to the empty file that will be used as the base for the block files.
    - `recreate_scratch`: If set to true, the snapshotter will recreate the scratch file if it is missing.

After updating the configuration, containerd needs to restart:

```bash
sudo systemctl restart containerd
```

Verify that the blockfile snapshotter is properly configured with:

```console
$ sudo ctr plugin ls | grep blockfile
   io.containerd.snapshotter.v1           blockfile               linux/amd64    ok
```

### Install nerdctl

To easily interact with containerd,
[nerdctl](https://github.com/containerd/nerdctl) offers a Docker-compatible CLI
experience. The following commands download and install version
[[ versions.nerdctl ]], which the end-to-end tests of `urunc` use.

```bash
NERDCTL_VERSION=[[ versions.nerdctl ]]
NERDCTL_ARCHIVE="nerdctl-$NERDCTL_VERSION-linux-$(dpkg --print-architecture).tar.gz"
release_url="https://github.com/containerd/nerdctl/releases/download/v$NERDCTL_VERSION"
wget -qO $NERDCTL_ARCHIVE $release_url/$NERDCTL_ARCHIVE
wget -qO- $release_url/SHA256SUMS | grep " $NERDCTL_ARCHIVE\$" | sha256sum -c && \
  sudo tar --no-same-owner --no-overwrite-dir -C /usr/local/bin -xzvf $NERDCTL_ARCHIVE
rm -f $NERDCTL_ARCHIVE
```

## Step 2: Install all supported monitors

This section includes the installation of all supported monitors and
`virtiofsd`. For ease of use, the
[monitors-build repository](https://github.com/urunc-dev/monitors-build)
contains releases with various versions of these monitors and tools.
Alternatively, each monitor can be downloaded and installed following the
respective installation guide.

### Option 1: Using the monitors-build repository

The [monitors-build repository](https://github.com/urunc-dev/monitors-build)
provides a reference setup for building and distributing static binaries of
monitors and tools for `urunc`. In the [releases
page](https://github.com/urunc-dev/monitors-build/releases) there are archives
with all monitor artifacts for specific versions. However, users can request the
creation of a new release with different versions. More information can be found
in the [respective section of the repository's README
file](https://github.com/urunc-dev/monitors-build?tab=readme-ov-file#how-to-use).

Each release provides, for every architecture, an archive with all the
monitors and tools. The archive is named after their versions, followed by the
architecture.

The following commands install the monitors of the
`v[[ versions.monitors_build ]]` release in `/opt/urunc`. They take the URL and
the SHA-256 checksum of the archive from the GitHub API with `jq`. Then, they
verify the checksum before the installation:

```bash
ARCH="$(dpkg --print-architecture)"
MONITORS_BUILD_VERSION=v[[ versions.monitors_build ]]
release_url="https://api.github.com/repos/urunc-dev/monitors-build/releases/tags/${MONITORS_BUILD_VERSION}"
# Pick the archive with all the monitors for this architecture
ASSET=$(wget -qO- "${release_url}" | jq -c --arg arch "${ARCH}" 'first(.assets[] | select(.name | test("_.*-" + $arch + "\\.tar\\.gz$")))')
ARCHIVE=$(echo "${ASSET}" | jq -r .name)
DIGEST=$(echo "${ASSET}" | jq -r .digest)
wget "$(echo "${ASSET}" | jq -r .browser_download_url)"
echo "${DIGEST#sha256:}  ${ARCHIVE}" | sha256sum -c && \
  sudo tar --no-same-owner --no-overwrite-dir -C /opt -xzvf ${ARCHIVE}
rm ${ARCHIVE}
```

Any other [release](https://github.com/urunc-dev/monitors-build/releases) from
`v0.2.0` on can be used instead, by setting `MONITORS_BUILD_VERSION` to its
tag.

After downloading all the binaries, we need to let `urunc` know where they are.
Therefore, three fields need to be updated in [`urunc`'s
configuration](configuration.md):

1. the `path` field of each monitor,
2. the `data_files` field of QEMU,
3. the `path` field of virtiofsd.

Change or append the following lines in `urunc`'s configuration
(on arm64, QEMU's binary is `qemu-system-aarch64`):

```toml title="/etc/urunc/config.toml"
[monitors.qemu]
path = "/opt/urunc/bin/qemu-system-x86_64"
data_files = ["/opt/urunc/share/qemu/qemu"]

[monitors.firecracker]
path = "/opt/urunc/bin/firecracker"

[monitors.cloud-hypervisor]
path = "/opt/urunc/bin/cloud-hypervisor"

[monitors.hyperlight-unikraft]
path = "/opt/urunc/bin/hluk"

[monitors.hvt]
path = "/opt/urunc/bin/solo5-hvt"

[monitors.spt]
path = "/opt/urunc/bin/solo5-spt"

[extra_binaries.virtiofsd]
path = "/opt/urunc/bin/virtiofsd"
```

### Option 2: Fetching or building from source

Alternatively, each monitor can be simply downloaded or built from source.

A monitor that is dynamically linked, like the QEMU package of a distribution or
Solo5 built from source, needs its shared libraries listed in the `host_libs`
field of [`urunc`'s configuration](configuration.md#monitor-fields). In
addition, QEMU needs its data files, or a single directory with all of them,
listed in the `data_files` field.

#### Solo5

For Solo5, the only option is to build from source, by cloning the
[respective repository](https://github.com/Solo5/solo5) and using the commands below.

```bash
git clone -b v[[ versions.solo5 ]] https://github.com/Solo5/solo5.git
cd solo5
./configure.sh && make -j$(nproc)
sudo cp tenders/hvt/solo5-hvt /usr/local/bin
sudo cp tenders/spt/solo5-spt /usr/local/bin
```

!!! note

    Building both `solo5-hvt` and `solo5-spt` requires `libseccomp-dev` and `pkg-config`.

#### QEMU

[QEMU](https://www.qemu.org/) is a popular VMM and emulator which is available
as a package from the vast majority of Linux distributions. In apt-based
distributions:

```bash
sudo apt install qemu-system
```

#### Firecracker

[Firecracker](https://github.com/firecracker-microvm/firecracker) provides
releases with statically-built binaries. Due to some
[issues](https://github.com/unikraft/unikraft/issues/1410) of Unikraft with
newer versions of Firecracker, the following commands install version
[[ versions.firecracker ]]:

```bash
ARCH="$(uname -m)"
VERSION="v[[ versions.firecracker ]]"
release_url="https://github.com/firecracker-microvm/firecracker/releases"
ARCHIVE="firecracker-${VERSION}-${ARCH}.tgz"
curl -fsSL ${release_url}/download/${VERSION}/${ARCHIVE} -o ${ARCHIVE}
# Verify the archive, and rename the binary to "firecracker"
curl -fsSL ${release_url}/download/${VERSION}/${ARCHIVE}.sha256.txt | sha256sum -c && \
  tar --no-same-owner -xzf ${ARCHIVE} && \
  sudo install -m 755 release-${VERSION}-${ARCH}/firecracker-${VERSION}-${ARCH} /usr/local/bin/firecracker
rm -fr release-${VERSION}-${ARCH} ${ARCHIVE}
```

#### Cloud Hypervisor

[Cloud Hypervisor](https://github.com/cloud-hypervisor/cloud-hypervisor)
provides releases with statically-built binaries. To get a specific version
(e.g. v[[ versions.clh ]]), with `jq` to read its SHA-256 checksum from the
GitHub API:

```bash
ARCH="$(uname -m)"
VERSION="v[[ versions.clh ]]"
release_url="https://api.github.com/repos/cloud-hypervisor/cloud-hypervisor/releases/tags/${VERSION}"
if [ "$ARCH" = "x86_64" ]; then
  CLH_BINARY=cloud-hypervisor-static
else
  CLH_BINARY=cloud-hypervisor-static-${ARCH}
fi
ASSET=$(wget -qO- "${release_url}" | jq -c --arg name "${CLH_BINARY}" '.assets[] | select(.name == $name)')
DIGEST=$(echo "${ASSET}" | jq -r .digest)
wget -qO cloud-hypervisor "$(echo "${ASSET}" | jq -r .browser_download_url)"
echo "${DIGEST#sha256:}  cloud-hypervisor" | sha256sum -c && \
  sudo install -m 755 cloud-hypervisor /usr/local/bin/cloud-hypervisor
rm cloud-hypervisor
```

#### Hyperlight-unikraft

[Hyperlight-unikraft](https://github.com/hyperlight-dev/hyperlight-unikraft)
ships its host as the `hluk` binary, which embeds the Unikraft kernel it boots.
The release provides a prebuilt, statically linked `hluk` for x86_64 and
aarch64 Linux:

```bash
ARCH="$(uname -m)"
VERSION="v[[ versions["hyperlight-unikraft"] ]]"
release_url="https://github.com/hyperlight-dev/hyperlight-unikraft/releases"
ARCHIVE="hluk-${VERSION}-${ARCH}-unknown-linux-musl.tar.gz"
curl -fsSL ${release_url}/download/${VERSION}/${ARCHIVE} -o ${ARCHIVE}
curl -fsSL ${release_url}/download/${VERSION}/SHA256SUMS | grep " ${ARCHIVE}\$" | sha256sum -c && \
  tar --no-same-owner -xzf ${ARCHIVE} && \
  sudo install -m0755 hluk /usr/local/bin/hluk
rm -f hluk ${ARCHIVE}
```

We recommend this static (musl) build of `hluk` for use with `urunc`.

Alternatively, `hluk` can be installed from
[crates.io](https://crates.io/crates/hyperlight-unikraft) with
`cargo install hyperlight-unikraft`.

#### hvi

Building a statically linked binary of
[hvi](https://github.com/brig-sh/hvi-vmm) is recommended for ease of use
(dynamically linked binaries require additional `host_libs` configuration):

```bash
git clone https://github.com/brig-sh/hvi-vmm.git
cd hvi-vmm
rustup target add x86_64-unknown-linux-musl
cargo build --release --target x86_64-unknown-linux-musl
sudo install -m0755 target/x86_64-unknown-linux-musl/release/hvi /usr/local/bin/hvi
```

#### Virtiofsd

As an alternative to 9pfs, `urunc` can configure QEMU to use
[virtiofs](https://virtio-fs.gitlab.io/). To do that, `virtiofsd` is necessary.
By default `urunc` searches for the `virtiofsd` binary under `/usr/libexec`.
However, the path for virtiofsd can be set in the respective section of
[`urunc`'s configuration](configuration.md#extra-binaries-configuration).
The following commands download and install a
release from the GitLab [repository of
virtiofsd](https://gitlab.com/virtio-fs/virtiofsd):

```bash
VIRTIOFSD_DIR=$(mktemp -d)
wget -qO $VIRTIOFSD_DIR/virtiofsd.zip https://gitlab.com/-/project/21523468/uploads/0298165d4cd2c73ca444a8c0f6a9ecc7/virtiofsd-v1.13.2.zip
echo "ff5304682a27975b5523ac3c9581c131ffab7d44bec6d2a0c001fec02bdb380c  $VIRTIOFSD_DIR/virtiofsd.zip" | sha256sum -c && \
  unzip -d $VIRTIOFSD_DIR $VIRTIOFSD_DIR/virtiofsd.zip && \
  sudo install -m 755 $VIRTIOFSD_DIR/target/x86_64-unknown-linux-musl/release/virtiofsd /usr/libexec/virtiofsd
rm -rf "$VIRTIOFSD_DIR"
```

## Step 3: Install urunc and configure containerd

### Installing urunc

To install `urunc`, there are three options:

1. building from source,
2. grabbing the binaries from the latest release, or
3. grabbing the binaries from the latest commit in main.

#### Option 1: Building from source

In order to build `urunc` from source, a recent version of Go should
be sufficient. Let's download Go [[ versions.go ]]:

```bash
GO_VERSION=[[ versions.go ]]
wget -q https://go.dev/dl/go${GO_VERSION}.linux-$(dpkg --print-architecture).tar.gz
sudo mkdir /usr/local/go${GO_VERSION}
sudo tar -C /usr/local/go${GO_VERSION} -xzf go${GO_VERSION}.linux-$(dpkg --print-architecture).tar.gz
sudo tee -a /etc/profile > /dev/null << EOT
export PATH=\$PATH:/usr/local/go$GO_VERSION/go/bin
EOT
rm -f go${GO_VERSION}.linux-$(dpkg --print-architecture).tar.gz
```

!!! note

    A re-login to the shell might be necessary for the `PATH` update.

With Go installed, building and installing `urunc` is as easy as executing the
following commands:

```bash
git clone https://github.com/urunc-dev/urunc.git
cd urunc
make && sudo make install
cd ..
```

#### Option 2: Install latest release

Alternatively, to get the latest
[release](https://github.com/urunc-dev/urunc/releases). The commands take the
URL and the SHA-256 checksum of each binary from the GitHub API with `jq`, and
verify the checksum before the installation:

```bash
release_url="https://api.github.com/repos/urunc-dev/urunc/releases/latest"
URUNC_BINARY_FILENAME="urunc_static_$(dpkg --print-architecture)"
ASSET=$(wget -qO- "${release_url}" | jq -c --arg name "$URUNC_BINARY_FILENAME" '.assets[] | select(.name == $name)')
DIGEST=$(echo "${ASSET}" | jq -r .digest)
wget -qO $URUNC_BINARY_FILENAME "$(echo "${ASSET}" | jq -r .browser_download_url)"
echo "${DIGEST#sha256:}  $URUNC_BINARY_FILENAME" | sha256sum -c && \
  sudo install -m 755 $URUNC_BINARY_FILENAME /usr/local/bin/urunc
rm $URUNC_BINARY_FILENAME
```

And for `containerd-shim-urunc-v2`:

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

#### Option 3: Install from latest artifacts (tip of the main branch)

Alternatively, to get a `urunc` binary based on the main branch, use the
rolling [`nightly`](https://github.com/urunc-dev/urunc/releases/tag/nightly)
pre-release. As above, the commands need `jq`:

```bash
release_url="https://api.github.com/repos/urunc-dev/urunc/releases/tags/nightly"
URUNC_BINARY_FILENAME="urunc_static_$(dpkg --print-architecture)"
ASSET=$(wget -qO- "${release_url}" | jq -c --arg name "$URUNC_BINARY_FILENAME" '.assets[] | select(.name == $name)')
DIGEST=$(echo "${ASSET}" | jq -r .digest)
wget -qO $URUNC_BINARY_FILENAME "$(echo "${ASSET}" | jq -r .browser_download_url)"
echo "${DIGEST#sha256:}  $URUNC_BINARY_FILENAME" | sha256sum -c && \
  sudo install -m 755 $URUNC_BINARY_FILENAME /usr/local/bin/urunc
rm $URUNC_BINARY_FILENAME
```

And for `containerd-shim-urunc-v2`:

```bash
release_url="https://api.github.com/repos/urunc-dev/urunc/releases/tags/nightly"
CONTAINERD_BINARY_FILENAME="containerd-shim-urunc-v2_static_$(dpkg --print-architecture)"
ASSET=$(wget -qO- "${release_url}" | jq -c --arg name "$CONTAINERD_BINARY_FILENAME" '.assets[] | select(.name == $name)')
DIGEST=$(echo "${ASSET}" | jq -r .digest)
wget -qO $CONTAINERD_BINARY_FILENAME "$(echo "${ASSET}" | jq -r .browser_download_url)"
echo "${DIGEST#sha256:}  $CONTAINERD_BINARY_FILENAME" | sha256sum -c && \
  sudo install -m 755 $CONTAINERD_BINARY_FILENAME /usr/local/bin/containerd-shim-urunc-v2
rm $CONTAINERD_BINARY_FILENAME
```

### Add urunc runtime to containerd

Finally, `urunc` needs to be configured as a runtime in containerd. Make sure to
set the chosen snapshotter (`devmapper` or `blockfile`). The name of the urunc
runtime table depends on the `version` field at the top of containerd's
configuration:

/// tab | containerd v2.x

If the configuration has `version = 3` or later (the default of containerd
v2.x), find and change or append the following lines:

```toml title="/etc/containerd/config.toml"
[plugins.'io.containerd.cri.v1.runtime'.containerd.runtimes.urunc]
    runtime_type = "io.containerd.urunc.v2"
    container_annotations = ["com.urunc.unikernel.*"]
    pod_annotations = ["com.urunc.unikernel.*"]
    snapshotter = "devmapper"
```

///

/// tab | containerd v1.x

If the configuration has `version = 2` (the default of containerd v1.x), find
and change or append the following lines:

```toml title="/etc/containerd/config.toml"
[plugins."io.containerd.grpc.v1.cri".containerd.runtimes.urunc]
    runtime_type = "io.containerd.urunc.v2"
    container_annotations = ["com.urunc.unikernel.*"]
    pod_annotations = ["com.urunc.unikernel.*"]
    snapshotter = "devmapper"
```

///

After updating the configuration, containerd needs to restart:

```bash
sudo systemctl restart containerd
```

## Run example unikernels

Now, let's run some unikernels for every sandbox monitor, to make sure
everything was installed correctly.

### Run a Redis Rumprun unikernel over Solo5-hvt

```bash
sudo nerdctl run --rm -ti --runtime io.containerd.urunc.v2 \
    harbor.nbfc.io/nubificus/urunc/redis-hvt-rumprun-block:latest
```

??? example "Example output"

    ```text
    2:M 02 Dec 22:40:38.390 # Server started, Redis version 3.0.6
    2:M 02 Dec 22:40:38.391 * The server is now ready to accept connections on port 6379
    ```

### Run a Redis Rumprun unikernel over Solo5-spt with devmapper

```bash
sudo nerdctl run --rm -ti --snapshotter devmapper --runtime io.containerd.urunc.v2 \
    harbor.nbfc.io/nubificus/urunc/redis-spt-rumprun-raw:latest
```

??? example "Example output"

    ```text
    2:M 02 Dec 22:44:14.451 # Server started, Redis version 3.0.6
    2:M 02 Dec 22:44:14.451 * The server is now ready to accept connections on port 6379
    ```

### Run an NGINX Unikraft unikernel over QEMU { #run-a-nginx-unikraft-unikernel-over-qemu }

```bash
sudo nerdctl run --rm -ti --runtime io.containerd.urunc.v2 \
    harbor.nbfc.io/nubificus/urunc/nginx-qemu-unikraft-initrd:latest
```

??? example "Example output"

    ```text
    Powered by
    o.   .o       _ _               __ _
    Oo   Oo  ___ (_) | __ __  __ _ ' _) :_
    oO   oO ' _ `| | |/ /  _)' _` | |_|  _)
    oOo oOO| | | | |   (| | | (_) |  _) :_
     OoOoO ._, ._:_:_,\_._,  .__,_:_, \___)
          Epimetheus 0.12.0~4c7352c0-custom
    ```

### Run an NGINX Unikraft unikernel over Firecracker { #run-a-nginx-unikraft-unikernel-over-firecracker }

```bash
sudo nerdctl run --rm -ti --runtime io.containerd.urunc.v2 \
    harbor.nbfc.io/nubificus/urunc/nginx-firecracker-unikraft-initrd:latest
```

??? example "Example output"

    ```text
    Powered by
    o.   .o       _ _               __ _
    Oo   Oo  ___ (_) | __ __  __ _ ' _) :_
    oO   oO ' _ `| | |/ /  _)' _` | |_|  _)
    oOo oOO| | | | |   (| | | (_) |  _) :_
     OoOoO ._, ._:_:_,\_._,  .__,_:_, \___)
                    Pandora 0.15.0~97523b55
    ```
