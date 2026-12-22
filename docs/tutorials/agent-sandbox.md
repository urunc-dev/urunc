# urunc with Agent Sandbox

[Agent Sandbox](https://agent-sandbox.sigs.k8s.io) is a Kubernetes SIG Apps
project that manages isolated, stateful, singleton workloads, such as the
runtimes of AI agents. It provides the `Sandbox` API and its controller, and
leaves the isolation to the container runtime that the pod requests through its
RuntimeClass.

With `urunc` as that runtime, every sandbox gets its own guest kernel inside a
microVM. The workload itself does not change. This tutorial follows the [urunc
example](https://github.com/kubernetes-sigs/agent-sandbox/tree/main/examples/urunc-sandbox)
of the Agent Sandbox repository. It runs the
[`python-runtime-sandbox`](https://github.com/kubernetes-sigs/agent-sandbox/tree/main/examples/python-runtime-sandbox)
server, a FastAPI application that executes commands on request, as a Linux
guest over QEMU.

## Prerequisites

- A Kubernetes cluster whose nodes have `/dev/kvm`.
- `urunc` on the nodes and the `urunc` RuntimeClass, as in [urunc on
  Kubernetes](How-to-urunc-on-k8s.md). Alternatively, the
  [`setup.sh`](https://github.com/kubernetes-sigs/agent-sandbox/blob/main/examples/urunc-sandbox/setup.sh)
  script of the example installs both.
- Docker with BuildKit, and a registry that the cluster can pull from.
- `envsubst`, from GNU gettext.

## Install the Agent Sandbox controller

Install the controller along with its extensions:

```bash
kubectl apply -f https://github.com/kubernetes-sigs/agent-sandbox/releases/download/v[[ versions.agent_sandbox ]]/sandbox-with-extensions.yaml
kubectl -n agent-sandbox-system rollout status deployment/agent-sandbox-controller
```

## Build the sandbox image

[bunny](https://github.com/nubificus/bunny) builds the image from the
Dockerfile of the example, as long as the Dockerfile starts with its
`#syntax` line. It then attaches a Linux kernel and
[urunit](https://github.com/nubificus/urunit), the init of the guest.

Get the example and prepend the `#syntax` line to a copy of its Dockerfile:

```bash
git clone --depth 1 https://github.com/kubernetes-sigs/agent-sandbox.git
cd agent-sandbox/examples/urunc-sandbox
{ echo '#syntax=harbor.nbfc.io/nubificus/bunny:latest'; \
  cat ../python-runtime-sandbox/Dockerfile; } > /tmp/Dockerfile.urunc
```

Build the image and push it to the registry:

```bash
export IMAGE=registry.example.com/python-runtime-sandbox-urunc:latest
docker build -f /tmp/Dockerfile.urunc -t ${IMAGE} ../python-runtime-sandbox
docker push ${IMAGE}
```

!!! tip

    In a [kind](Running-urunc-with-kind.md) cluster, `kind load docker-image
    ${IMAGE}` copies the image to the nodes without a registry. In that case,
    set `imagePullPolicy: IfNotPresent` in the manifest below.

## Create the sandbox

The `sandbox-urunc.yaml` manifest of the example requests the `urunc`
RuntimeClass for the pod of the sandbox:

```yaml title="sandbox-urunc.yaml"
apiVersion: agents.x-k8s.io/v1beta1
kind: Sandbox
metadata:
  name: urunc-example
spec:
  service: true
  podTemplate:
    metadata:
      labels:
        sandbox: urunc
    spec:
      runtimeClassName: ${RUNTIME_CLASS_NAME}
      containers:
      - name: python-runtime
        image: ${IMAGE}
        imagePullPolicy: Always
        ports:
        - containerPort: 8888
          name: http
```

Fill in the two variables and create the sandbox:

```bash
export RUNTIME_CLASS_NAME=urunc
envsubst < sandbox-urunc.yaml | kubectl apply -f -
kubectl wait --for=condition=Ready sandbox/urunc-example --timeout=5m
```

With `spec.service: true`, the controller also creates a headless Service, so
other pods reach the sandbox as `urunc-example`.

## Use the sandbox

Ask the server for its status from another pod:

```bash
kubectl run client --rm -it --image=curlimages/curl --restart=Never -- \
  curl -s http://urunc-example:8888
```

```json
{"status":"ok","message":"Sandbox Runtime is active."}
```

Then, run a command inside the sandbox, e.g. `uname -r`:

```bash
kubectl run client --rm -it --image=curlimages/curl --restart=Never -- \
  curl -s -X POST http://urunc-example:8888/execute \
  -H 'Content-Type: application/json' -d '{"command":"uname -r"}'
```

```json
{"stdout":"6.18.0urunc\n","stderr":"","exit_code":0,"timed_out":false}
```

The kernel of the sandbox differs from the kernel of the node, which `kubectl
get nodes -o wide` shows. Hence, the command ran inside the microVM, on its own
kernel.

!!! note

    `urunc` runs no agent inside the guest, so `kubectl exec` and `kubectl
    port-forward` do not work for the sandbox. That is why the commands above
    go through the `/execute` endpoint of the server.

!!! warning

    With CNI plugins that connect pods over point-to-point links, such as
    kindnet in kind, other pods on the same node cannot reach a `urunc` pod
    yet. In that case, query the sandbox from the node, e.g. with `docker exec
    <node> curl -s http://<pod IP>:8888` in kind.

## Size the microVM

`urunc` sets the memory of the sandbox from the memory limit of the container,
or from its [configuration](../configuration.md) without a limit. It sets the
vCPUs from the CPU limit, rounded up, or from the CPU request without a limit.
The [vCPU sizing policy](../configuration.md#number-of-vcpus) of the monitor can
change how the vCPUs are sized. For a heavier workload, set the limits in the
pod template:

```yaml
resources:
  limits:
    memory: 1Gi
    cpu: "2"
```

## Clean up

```bash
envsubst < sandbox-urunc.yaml | kubectl delete -f -
```
