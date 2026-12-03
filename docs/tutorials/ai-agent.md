# Sandboxing an AI agent

Coding agents write code and run shell commands on their own. Their skills,
plugins and prompts come from many places, and any of them can make the agent
do something harmful. Hence, it is safer to treat an agent as untrusted code
and keep it away from the host.

This tutorial runs [opencode](https://opencode.ai), an open source coding
agent, inside a `urunc` microVM. The agent gets its own Linux kernel, and it
sees only the directory that we share with it. The same steps apply to other
agents. It follows the [AI Agents? Not on my
host](https://nubificus.co.uk/blog/urunc_agent/) blog post.

## Prerequisites

- `urunc`, Qemu and `virtiofsd`, as in the [installation
  guide](../installation.md).
- Docker with BuildKit.

## Build the image

We start from the opencode image and add the tools that the agent needs for
our project, Go and git in this example. The `#syntax` line hands the file to
[bunny](https://github.com/nubificus/bunny), which adds a Linux kernel for
Qemu, [urunit](https://github.com/nubificus/urunit) as init, and the `urunc`
annotations:

```Dockerfile title="Containerfile"
#syntax=harbor.nbfc.io/nubificus/bunny:latest
FROM ghcr.io/anomalyco/opencode
RUN apk add git go
WORKDIR /app
```

Build it like any other image:

```bash
docker build -f Containerfile -t opencode-urunc .
```

## Run the agent

The agent works on a project directory that we share from the host. Create it
and start the web interface of opencode in a microVM:

```bash
mkdir -p project
docker run -d --name opencode -m 1024M --runtime io.containerd.urunc.v2 \
  -e OPENCODE_SERVER_PASSWORD=<password> \
  -v ${PWD}/project:/app \
  opencode-urunc web --hostname 0.0.0.0 --port 4096
```

The model provider of opencode needs its API key, which we pass as one more
`-e` option. Please check the [providers of
opencode](https://opencode.ai/docs/providers/) for the name of the variable.

Find the IP of the container and open `http://<IP>:4096` in a browser. The
browser asks for the user `opencode` and the password above.

```console
$ docker inspect opencode | grep IPAddress
                    "IPAddress": "172.17.0.2",
```

Everything that the agent writes in `/app` appears in `project` on the host.

## Verify the isolation

The agent runs on the kernel of the microVM, not on the kernel of the host. To
check it, run a shell in the same image instead of opencode:

```bash
docker run --rm -m 1024M --runtime io.containerd.urunc.v2 \
  --entrypoint /urunit opencode-urunc /bin/sh -c "uname -r; go version"
```

```console
6.18.0urunc
go version go1.26.11 linux/amd64
```

The kernel version differs from the output of `uname -r` on the host.

!!! warning

    The microVM protects the host kernel, filesystem and processes. However,
    the agent can still read, change or delete anything in the shared
    directory, and it can reach the network. Share only what the agent needs,
    and keep secrets out of that directory.

## Next steps

- For more control over the kernel and the init of the guest, use a bunnyfile,
  as in [Running existing containers over
  Linux](existing-container-linux.md#preparing-the-image).
- To run agents as Kubernetes workloads, see [urunc with Agent
  Sandbox](agent-sandbox.md).
- To stop the agent, run `docker rm -f opencode`.
