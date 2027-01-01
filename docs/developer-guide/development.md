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
uses for its end-to-end tests. The following commands will install `crictl`:

```bash
VERSION="v1.30.0" # check latest version in /releases page
ARCH="$(dpkg --print-architecture)"
wget https://github.com/kubernetes-sigs/cri-tools/releases/download/$VERSION/crictl-$VERSION-linux-$ARCH.tar.gz
sudo tar zxvf crictl-$VERSION-linux-$ARCH.tar.gz -C /usr/local/bin
rm -f crictl-$VERSION-linux-$ARCH.tar.gz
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

Images pulled by end-to-end tests are removed by default. To keep them, set
`URUNC_E2E_TEST_KEEP_IMAGES=1` when running any end-to-end target, for example
`sudo make test_nerdctl URUNC_E2E_TEST_KEEP_IMAGES=1` or
`sudo make e2etest URUNC_E2E_TEST_KEEP_IMAGES=1`.

!!! note
    When running `make` commands for `urunc` that will use go (i.e. build,
    unittest, unittest_nonroot, e2etest) you might need to specify the path
    to the go binary with `sudo GO=$(which go) make`.

## Next steps

For information on debugging `urunc` containers, see the [Debugging Guide](debugging.md).
