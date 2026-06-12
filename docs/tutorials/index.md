# Guides

In this section we include some end-to-end guides on deploying
`urunc`-compatible workloads to various environments.

## Kubernetes

- [urunc on Kubernetes](How-to-urunc-on-k8s.md): install `urunc` in an
  existing cluster, manually or with `urunc-deploy`, and run a unikernel as a
  pod.
- [urunc with kind](Running-urunc-with-kind.md): set up `urunc` in a local
  kind cluster and deploy a test unikernel.
- [urunc on Amazon EKS](eks-tutorial.md): provision an EKS cluster from
  scratch and prepare its nodes for `urunc`.
- [urunc with Knative](knative.md): deploy Knative Serving with `urunc`
  support and run unikernels as serverless services.
- [urunc with Agent Sandbox](agent-sandbox.md): use `urunc` as the runtime of
  the sandboxes that Agent Sandbox manages.

## Environments

- [urunc on WSL2](Running-urunc-on-wsl2.md): set up `urunc` inside a WSL2
  instance on a Windows host and run a unikernel.

## Workloads

- [Running existing containers over Linux](existing-container-linux.md): boot
  the rootfs of an existing container image on top of a minimal Linux kernel.
- [Sandboxing an AI agent](ai-agent.md): run a coding agent inside a microVM,
  with access only to the directory that we share.
- [Running FreeBSD workloads](freebsd-workloads.md): run an application over
  FreeBSD as a microVM.
- [Running vAccel-enabled containers](Running-vaccel-with-urunc.md): give
  Linux containers access to hardware acceleration through vAccel.

## Building and packaging

- [Building and packaging unikernels](../package/index.md): the annotations
  of a `urunc` image and the tools that build one.
- [Packaging pre-built unikernels](../package/pre-built.md): package an
  existing unikernel binary as an OCI image.
- [Reusing OCI images that contain unikernels](../package/reuse.md): add the
  `urunc` annotations to an image that already contains a unikernel.
- [Packaging the root filesystem of a unikernel](../package/rootfs.md): the
  storage options of each guest and how to build a rootfs for them.

## Security

- [Non-root execution of the monitor](Non-root-monitor-execution.md): run the
  monitor with the user of the container instead of root.
