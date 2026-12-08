# v0.8.2

## What's Changed

### Security

This release includes fixes for the following security issues (both pending
identification numbers):
* [GHSA-8x6f-qjp4-6xpq](https://github.com/urunc-dev/urunc/security/advisories/GHSA-8x6f-qjp4-6xpq)
  Host file tampering and code execution as the monitor process through symlinks in nested volumes
* [GHSA-8pv3-p668-qqw8](https://github.com/urunc-dev/urunc/security/advisories/GHSA-8pv3-p668-qqw8)
  Host block device corruption through device nodes in the container image

### New features

* Proper support for [hyperlight-unikraft](https://github.com/hyperlight-dev/hyperlight-unikraft) through its `hluk` CLI
* Resume a `hluk` snapshot instead of booting the guest, through the new `com.urunc.unikernel.snapshot` annotation
* Networking for `hluk` guests
* Ship and install `hluk` through `urunc-deploy`
* Pass the container's host name in Linux's kernel boot parameters

### Breaking changes

* The new `host_libs` field lists the host libraries that `urunc` mounts in the monitor's execution environment, for every monitor and extra binary. Nothing is mounted by default
* The `data_files` field replaces the `data_path` field of a monitor and lists the host paths of Qemu's data files. Nothing is mounted by default
* Fail on invalid urunc configuration files
* Pass the application command to `urunit` through its config in Linux guests

### Internals

* Migrate the urunc shim to containerd v2 and task API v3 with backwards compatibility
* Check the monitor's resources at `urunc create`, before changing the host
* Do not mount host kernel filesystems to the container's shared rootfs, copy only regular files from bind mounts into the guest rootfs
* Proper recognition of bind mounts through the spec's options
* Set the gateway in Hermit's boot arguments
* Run the hooks sequentially, in the listed order
* Perform the network cleanup in `urunc delete`
* Rely on the seccomp filter of Solo5-hvt and drop the extra filter of `urunc`
* Fix linting issues
* Bound the cleanup `kubectl` calls of `urunc-deploy` with a timeout
* Share the Solo5 command line between hvt and spt
* Update Go to v1.27.3 and the Go dependencies

### CI/CD

* Add fuzz targets for `urunc.json`, `patchConfigJSON` and `fetchUruncAnnotations`, and a `make fuzz` target
* Fuzz nightly with ClusterFuzzLite, prune the corpus and upload the results to code scanning
* Keep the versions of the end-to-end environment in one place, take the Go version from `go.mod` and run every job on Ubuntu 24.04
* Build the `urunc-deploy` image from the checked-out source
* Add a Makefile target to build the `urunc-deploy` image locally
* Install the monitors from monitors-build releases
* Fix the build and the signatures of the `urunc-deploy` images, rebuild them on `go.mod` and `go.sum` changes, and test that `hluk` boots a guest
* Harden the workflows: drop unused permissions and persisted checkout credentials, expand inputs through the environment, lint every commit of a pull request, stop test checks from ignoring errors, merge only on approvals from writers and push with the `urunc-bot` token
* Update golangci-lint to v2.15 and the GitHub actions

### Documentation

* Update the Knative tutorial and deployment manifests
* Update the installation page with the instructions for the monitors-build repository
* Add an `ADOPTERS.md` file with the first entries
* Update the kind tutorial
* Rework the site: new theme, pages grouped in tabs with an overview, a landing page, new figures and recorded examples
* Add a page of benchmarks and tutorials for AI agents
* Correct the content of the pages against the code and fix broken links and anchors
* Update and shorten the README

**Full Changelog**: https://github.com/urunc-dev/urunc/compare/v0.8.1...v0.8.2

# Previous Releases:

# v0.8.1

## What's Changed

### New features

* Support for [FreeBSD](https://www.freebsd.org/) guests over Qemu and
  Firecracker
* Control socket for each monitor (QMP for Qemu, API socket for Firecracker and
  Cloud Hypervisor)
* Override any value of the urunc configuration through `URUNC_*` environment
  variables in the `urunc-deploy` DaemonSet

### Internals

* Set the DNS server of Unikraft guests from the container's `resolv.conf`
* Terminate Firecracker when receiving SIGTERM and SIGINT
* Do not set the MTU option in Cloud Hypervisor's network device, since it
  requires `CAP_NET_ADMIN`
* Let each guest set its own 9pfs cli options and use `remap` for the
  `multidevs` option of 9pfs
* Add default monitor values for hyperlight-unikraft in the urunc configuration
* Refactor block-based mounts discovery using moby;s mountinfo package.
* Add the missing urunc options to the default configuration shipped with `urunc-deploy`
* Correctly parse the containerd major version in `urunc-deploy`
* Restart containerd before removing the cleanup label in `urunc-deploy`
* Allow the cleanup preStop hook of `urunc-deploy` to exit
* Clean up the containerd configuration on `urunc-deploy` uninstall, even without access to
  the API server
* Do not signal or stop a monitor whose PID is unknown, treat it as stopped instead
* Update Go dependencies

### CI/CD

* Replace the S3 binaries upload with a rolling `nightly` pre-release that
  contains the binaries built from the main branch
* Run the end-to-end tests of a PR against the base branch's test code and run
  them again with the PR's tests when the PR changes them
* Remove dead code and unused inputs from workflows and honor input refs
* Fix the spell check ignoring text between inline code blocks and remove
  misspelled words from the project dictionary
* Update GitHub actions

### Documentation

* Improve the wording of the `urunc-deploy` uninstall instructions
* Fix typos and grammar across the documentation

**Full Changelog**: https://github.com/urunc-dev/urunc/compare/v0.8.0...v0.8.1

# Previous Releases:

# v0.8.0

## What's Changed

### Security

This release includes fixes for the following security issues (both pending
identification numbers):
* [GHSA-crxr-jm9v-349c](https://github.com/urunc-dev/urunc/security/advisories/GHSA-crxr-jm9v-349c)
  Argument injection into the Sandbox monitor command line via unverified
  image/Pod annotations
* [GHSA-3385-hmpj-4678](https://github.com/urunc-dev/urunc/security/advisories/GHSA-3385-hmpj-4678)
  Path traversal of arbitrary host files through annotations 

### New features

* Support for vhost in Qemu's virtio networking
* Honor `XDG_RUNTIME_DIR` for the default runtime root when running rootless
* Add support for [Cloud Hypervisor](https://github.com/cloud-hypervisor/cloud-hypervisor) as a sandbox monitor
* Bind-mount devices instead of creating device nodes when running inside a user namespace
* Set the MTU of the tap device based on the respective value of the veth interface
* Initial support for [Hermit](https://github.com/hermit-os) unikernels over QEMU on amd64 (simple execution only; no network and mounts support)
* Initial support for [hyperlight-unikraft](https://github.com/hyperlight-dev/hyperlight) (simple execution only; networking and host directory mounts are not supported yet)
* Add `ps --format json` command
* Support signal handling in `urunc kill`
* Shim: add a containerd access session
* shim: read OCI manifest annotations through the containerd API
* Use annotation values for the MirageOS network and block device names
* Set the urunc configuration file through `URUNC_CONFIG_FILE` environment variable
* Add support for creating the monitor's execution environment with libcontainer

### Breaking changes

* `urunc-deploy` installs all artifacts under `/opt/urunc` and sets the respective urunc configuration under `/etc/urunc/config.toml`.
* Write the PID of the monitor process in the runtime-provided `--pid-file` after container creation
* The `com.urunc.unikernel.cmdline` annotations got deprecated
* Separate the container rootfs from the monitor rootfs
* Set vAccel disabled by default and it should be enabled from urunc configuration

### Internals

* Fix Firecracker configuration for invocations without network devices
* Discover the veth interface instead of assuming `eth0` in the monitor's network namespace
* Verify that the monitor command can be built before reporting a container as running and replace per-monitor `Execve` with a `PreExec` hook
* Improve error reporting and reliability in the test suite
* Update Go version, urunc dependencies and linter
* Prevent panics in hooks execution
* Fix chmod destination path for mounts
* Fix swallowed json.Marshal error i nFirecracker configuration
* Fix Qemu cli options to prevent terminal output corruption
* Scan for urunc tap devices in cleanup instead of using hardcoded values
* Fix error reporting from nsenter failures
* Set the correct netmask in MirageOS unikernels replacing hardcoded values
* Fall back to the mock metrics writer when the metrics file cannot be opened
* Validate container ID values
* Fix block device handling in case of block-based mounts
* Choose the rootfs based on annotations in the create step instead of urunc reexec
* Ensure default values for monitor and virtiofsd configuration
* Centralize the gathering of mounts and devices and move them to the create phase
* Only `pivot_root` when a mount namespace actually exists
* Replace the manual handling of mounts with the containerd's mount package
* Fix initrd update based on bind mounts for Unikraft unikernels
* Fix name of qemu binary in urunc-deploy generated urunc configuration, to cover aarch64 cases
* Replace string concatenation in the monitor cli argument construction
* Validate all user-defined annotations

### CI/CD

* Move image pulling for e2e tests to the setup phase and add retry logic
* Enable urunc debug logging in e2e and kind workflows
* Increase unit tests coverage
* Migrate e2e testing to ginkgo framework
* Set the tag of urunc-deploy based on the commit sha
* Remove the KVM setup step
* Capture container logs when a test fails
* Fix CNI configuration in the e2e tests setup

### Documentation

* Fix the urunc configuration options in the installation page
* Update copyright message in the website
* Add LLM policy, PR template and update contribution guide
* Fix and update the running existing Linux containers tutorial
* fix binary name in urunc installation from latest release
* Fix typos
* Remove shell prompt prefixes from README code blocks.
* Clarify the devmapper thinpool reload setup
* Update the urunc-deploy instructions to specify how a specific urunc-deploy image version can be used
* Enable and style the code block copy-to-clipboard feature

**Full Changelog**: https://github.com/urunc-dev/urunc/compare/v0.7.0...v0.8.0

# Previous Releases:

# v0.7.0

## What's Changed

### New features

* Copy the files defined in the mount list of the container inside the block rootfs of the guest
* Add support for `urunc` configuration file
* Add support for virtiofs
* Copy the files defined in the mount list of the container inside the initrd rootfs of the guest
* Improve debugging of `urunc` created containers in the host side
* Add support for attaching block-based mounts as block devices in the sandbox
* add vAccel support to `urunc`

### Breaking changes

* Use an initrd file to pass information from `urunc` to [urunit](https://github.com/nubificus/urunit#) for the execution environment of the Linux guest

### Internals

* Fix json construction for rumprun unikernels adding support for environment variables
* Update Go and dependencies
* Use the MAC address of veth as the guest's interface MAC address
* Improve network error logging and propagation
* Fail early in invalid unikernel configuration
* Set/Unset a [urunit](https://github.com/nubificus/urunit#) specific environment variable to instruct `urunit` to set the default route to eth0
* Ensure monitor process is killed in force deleting containers
* Slightly refactor the `Exec` monolith in unikontainers to improve guest's rootfs type selection and handling.
* Fix crictl configuration generation in crictl testing
* Fix container and snapshot deletion for ctr tests
* Increase tests' timeout due to slow image pulling
* Fix console parameter for Linux over Firecracker in aarch64 and update the seccomp filter of Solo5-hvt in aarch64
* Small refactor of the container delete path and fix entering the container's namespace
* Refactor and fix hook's execution context
* Improve metrics handling in `urunc`
* Fix handling of failures during the creation of the monitor's containerized environment

### CI/CD

* Complete the transition to the new [urunc repository](https://github.com/urunc-dev/urunc)
* Add scorecard workflow
* Use specific versions for tools and services
* Fix the commit and repo spell checker
* Add arm64 tests over Solo5-spt
* Add automated release action
* Add dependabot
* Prefetch Go packages before running end-to-end tests
* Add end-to-end Kubernetes tests using kind
* Harden workflows
* Apply security best practices
* Refactor the handling of Go version for CI jobs
* Set the correct image digest for Go alpine in urunc-deploy image building
* Cancel rest of tests in case of an error
* Introduce nightly tests
* Remove dependency on self-hosted runners
* Add testing for `urunc-deploy`

### Documentation

* Update Kubernetes tutorial
* Update Linux tutorial with the role of [urunit](https://github.com/nubificus/urunit#)
* Update instructions for installing Go and remove obsolete image references
* Add tutorial for using `urunc` with kind
* Centralize the version definition of the tools mentioned in docs
* Add instructions for using blockfile snapshotter with `urunc`
* Provide documentation for using the new [monitors-build repository](https://github.com/urunc-dev/monitors-build)

## New Contributors

Big thanks for all new contributors in `urunc`:

* [Maria Gkeka](https://github.com/mgkeka-nbfc)
* [Panagiotis Mavrikos](https://github.com/panosmaurikos)
* [zyfy29](https://github.com/zyfy29)
* [Dionisia Koronellou](https://github.com/DionisiaK4)
* [sankalp](https://github.com/codesmith25103)
* [Vasilis Liaskovitis](https://github.com/vliaskov)
* [Anastasia Mallikopoulou](https://github.com/amallikopoulou)
* [Medfouni Khitem](https://github.com/KhitemMed)

**Full Changelog**: https://github.com/urunc-dev/urunc/compare/v0.6.0...v0.7.0

# Previous Releases:

# v0.6.0

## What's Changed

### New features

* Add support for mewz unikernels
* Add support for cli options at the runtime
* Add support for environment variables, by passing the environment variables of the container in the unikernel
* Add support for existing containers, by booting a minimal Linux VM
* Add support for the creation and chroot to a new rootfs for monitor execution
* Add support for mounting volumes in the container's rootfs
* Add support for using the container's rootfs as the rootfs of the guest through 9pfs shared-fs.

### Breaking changes

* Replace `useDMBlock` annotation with `mountRootfs`.

### Internals

* Improve logging and error handling
* Update Unikraft cli handling to replicate kraftkit's behavior

### CI/CD

* Add workflow to publish docs automatically
* Migrate to GH runners for all CI actions
* fix invocation and update urunc-deploy building action
* Improve CI, by removing hardcoded repo values, running workflows in the correct context and removing org secret dependencies

### Misc

* Add security policy
* Give a new look in urunc's documentation, with the new logo, colors footer and easier copying of commands
* Update knative tutorial
* Add project governance
* Fix typos and update urunc documentation
* Update README with new info about urunc's community, Slack channel, roadmap and OpenSSF badge.

**Full Changelog**: https://github.com/urunc-dev/urunc/compare/v0.5.0...v0.6.0

## v0.5.0

## What's Changed

### New features

* Add support for all namespaces, except user namespaces
* Add support for MirageOS
* Add support for `urunc_deploy` and allow the easy installation and configuration of `urunc`, along with monitors, in existing Kubernetes clusters.
* Add support for non-root monitor execution

### Internals
* Update Go to version 1.24.1
* Update the unikernel interface and allow the use of unikernel-specific cli options when we spawn the Monitor:
  * `MonitorBlockCli()`: For block specific cli options
  * `MonitorNetCli()`: For net specific cli options
  * `MonitorCli()`: For other monitor cli options
* Spawn the monitor from container's rootfs
* Fix handling of devmapper and container's rootfs path.
* Fix readiness probe environment variable for Knative


### Building and CI/CD
* Handle warnings during container operations in end-to-end testing
* Update runners
* Transition to Incus for our end-to-end testing
* Add workflow to cleanup stale issues/PRs

### Misc
* Update yaml in kubernetes tutorial
* Add maintainers and Code of Conduct
* Add EKS tutorial in our docs
* Add Knative tutorial in our docs
* Update documentation regarding unikernel packaging, adding various examples and cases

**Full Changelog**: https://github.com/nubificus/urunc/compare/v0.4.0...v0.5.0

## v0.4.0

## What's Changed

#### New features

* Introduce support for seccomp in VMMs
* Support of block images inside `urunc`'s container image
* Support of configurable memory using memory limit from container's spec 
* Support for docker

#### Internals

- network cleanup: delete TC rules and TAP device upon killing the unikernel
- Enhance unikernel interface with functions to check supporting features: 
  - `Init()`  initializes the unikernel struct based on the unikernel arguments
  - `SupportsBlock()` returns a bool value, based on the block support of the respective unikernel.
  - `SupportsFS()` takes as an argument a filesystem type and checks if the unikernel supports that type.
- Partial unit tests for pkg/unikontainers
- Refactor devmapper snapshot handling
- Define new environment variable `USE_DEVMAPPER_AS_BLOCK` to use devmapper's snapshot as a block image for the unikernel
- Handle newer versions of Unikraft unikernels
- Enable NAT and IP forwarding in static networking

#### Annotations
* `com.urunc.unikernel.block`: Define the path to the block image for the unikernel inside the container image
* `com.urunc.unikernel.blkMntPoint`: Define the mountpoint of the block image for the unikernel
* `com.urunc.unikernel.unikernelVersion`: Specify the version of unikernel

#### Building and CI/CD
* Add action for unit testing
* Refactor Makefile and enhance its targets
* Restructure CI jobs and transition to ARC runners

#### Misc
* Bug fixes
* Refactor handling of normal containers and replace constants in paths and annotations
* Unikraft FC boot on arm64
* Huge refactor and update of `urunc`'s documentation. The documentation is available at https://nubificus.github.io/urunc/

**Full Changelog**: [https://github.com/nubificus/urunc/compare/v0.3.0...v0.4.0](https://github.com/nubificus/urunc/compare/v0.3.0...v0.4.0)

## v0.3.0

### What's Changed
* Fix race condition of accessing the init socket on large number of containers by @cmainas in https://github.com/nubificus/urunc/pull/15
* Handle unikernels requiring initrd by @gntouts in https://github.com/nubificus/urunc/pull/16
* Execute hooks concurrently to improve performance by @gntouts in https://github.com/nubificus/urunc/pull/17
* Add support for booting Unikraft unikernels over Qemu by @cmainas in https://github.com/nubificus/urunc/pull/18
* Add timestamps to measure performance by @gntouts in https://github.com/nubificus/urunc/pull/19
* Add end-to-end tests for Qemu-Unikraft by @gntouts in https://github.com/nubificus/urunc/pull/20
* Introduce support to boot up Firecracker with initrd by @cmainas in https://github.com/nubificus/urunc/pull/21
* Refactor end-to-end tests, Add firecracker-unikraft tests by @gntouts in https://github.com/nubificus/urunc/pull/22
* Wrap timestamp collection in logging function by @gntouts in https://github.com/nubificus/urunc/pull/24
* Add installation instructions for hypervisors by @gntouts in https://github.com/nubificus/urunc/pull/25
* ci: Add action to build & append git trailer by @gntouts in https://github.com/nubificus/urunc/pull/27
* ci: Update shutdown flag by @ananos in https://github.com/nubificus/urunc/pull/31
* hypervisors: Add machine option by @gntouts in https://github.com/nubificus/urunc/pull/33
* internal: move constants to separate pkg by @gntouts in https://github.com/nubificus/urunc/pull/34
* ci: Remove generated ssh key after artifact creation by @ananos in https://github.com/nubificus/urunc/pull/35
* Add a CONTRIBUTING document by @cmainas in https://github.com/nubificus/urunc/pull/29
* Network: Add static network mode by @gntouts in https://github.com/nubificus/urunc/pull/30

### New Contributors
* @cmainas made their first contribution in https://github.com/nubificus/urunc/pull/15
* @ananos made their first contribution in https://github.com/nubificus/urunc/pull/31

**Full Changelog**: https://github.com/nubificus/urunc/compare/v0.2.0...v0.3.0

## v0.2.0

### Changelog

- ([1ae5d5b](https://github.com/nubificus/urunc/commit/1ae5d5ba514a061bf14dbf01035a986b5cfb26e4)) Update installation instructions, add linting instructions (@gntouts)

- ([89fa71c](https://github.com/nubificus/urunc/commit/89fa71cc35f0bb3ce019e4c7b861dd43f49ead6b)) Add tests, update workflow triggers (@gntouts)
    - Add end to end tests for hvt hypervisor and rumprun unikernels using ctr, nerdctl, crictl.

- ([9271e4f](https://github.com/nubificus/urunc/commit/9271e4f2dd667c4c23b716ec10010ec6d7759671)) Refactor urunc to enhance code organization and maintainability (@gntouts)

    - Move urunc cmd tool code under cmd directory.
    - Introduce 'unikontainers' package to separate urunc cmd tool from the underlying logic responsible for handling unikernel containers.
    - Separate hypervisor and unikernel functionality into distinct packages.
    - Update solo5-hvt to v0.6.9
    - Rewrite IPC mechanism to allow for retrying failed communication attempts.
    - Use a runc-compatible logging configuration.

- ([3b577eb](https://github.com/nubificus/urunc/commit/3b577eb7fef8d83c3dbea5cbea5ca9d7e58d03fc)) Fix typo on Installation.md (#2) (@johnp41)

## v0.1.0

Initial v0.1.0 release of urunc.


# Release history
See
[CHANGELOG.md](https://github.com/urunc-dev/urunc/blob/main/CHANGELOG.md)
for more information on what changed in this and previous releases.
