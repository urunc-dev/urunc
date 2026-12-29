---
title: Set up a dev environment
description: "Dev environment setup guide"
---

# Set up a dev environment

## Prerequisites

Most of the steps are covered in the [installation](../installation.md) document.
Please refer to it for:

- installing a recent version of Go (e.g. [[ versions.go ]])
- installing `containerd` and `runc`
- setting up the devmapper snapshotter
- installing `nerdctl` and the `CNI` plugins
- installing the relevant sandbox monitors

## crictl installation

In addition to the above, we strongly suggest installing
[crictl](https://github.com/kubernetes-sigs/cri-tools/tree/master) which `urunc`
uses for its end-to-end tests. The following commands install the `crictl`
version that the CI of `urunc` uses. We strongly recommend checking the
archive against the `.sha256` file of the release before its installation.

```bash
VERSION="v[[ versions.crictl ]]"
ARCH="$(dpkg --print-architecture)"
CRICTL_ARCHIVE="crictl-${VERSION}-linux-${ARCH}.tar.gz"
curl -fsSL -o "${CRICTL_ARCHIVE}" "https://github.com/kubernetes-sigs/cri-tools/releases/download/${VERSION}/${CRICTL_ARCHIVE}" &&
  sudo tar --no-same-owner -zxvf "${CRICTL_ARCHIVE}" -C /usr/local/bin
rm -f "${CRICTL_ARCHIVE}"
```

Since default endpoints for `crictl` are now deprecated, we need to set them up:

```bash
sudo tee -a /etc/crictl.yaml > /dev/null <<'EOT'
runtime-endpoint: unix:///run/containerd/containerd.sock
image-endpoint: unix:///run/containerd/containerd.sock
timeout: 20
EOT
```

## urunc installation

The next step is to clone and build `urunc`:

```bash
git clone https://github.com/urunc-dev/urunc.git
cd urunc
make && sudo make install
```

At last, please validate that the dev environment has been set correctly
by running the:

- unit tests that need no root: `make unittest_nonroot`,

- all unit tests: `sudo make unittest` and

- end-to-end tests: `sudo make e2etest`, which uses `nerdctl`, `ctr`, `crictl`

  and `docker`. The tests of a single tool run with the respective target, e.g.
  `sudo make test_nerdctl`.

!!! note
    When running `make` commands for `urunc` that will use go (i.e. build,
    unittest, unittest_nonroot, e2etest) you might need to specify the path
    to the go binary with `sudo GO=$(which go) make`.

## Next steps

For information on debugging `urunc` containers, see the [Debugging Guide](debugging.md).
