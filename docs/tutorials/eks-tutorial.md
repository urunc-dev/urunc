# urunc on Amazon EKS

This tutorial sets up an Amazon EKS cluster that runs unikernels and
single-application VMs with `urunc`. We create the cluster with `eksctl`,
install `urunc` with `urunc-deploy`, and serve NGINX from three guests: Unikraft
on QEMU, Unikraft on Firecracker and Linux on Cloud Hypervisor.

`urunc` starts every container in a VM, so the nodes need KVM. EKS nodes are
EC2 instances, which are VMs themselves. Recent Intel instance families
support nested virtualization, so we do not need `.metal` instances for that.

We tested every step with EKS 1.37,
`urunc` v0.8.2, `eksctl` 0.234.0 and AWS CLI 2.35. The outputs below come
from that run.

## Before we start

We need three tools on the machine that drives the cluster:

- the [AWS CLI](https://docs.aws.amazon.com/cli/latest/userguide/getting-started-install.html),
  logged in to the account that will host the cluster,
- [`eksctl`](https://eksctl.io/installation/),
- [`kubectl`](https://kubernetes.io/docs/tasks/tools/).

We run every command of this tutorial on that machine. A few commands have to
run on a node. They go through `kubectl debug`, and we say so where they
appear.

`eksctl` creates IAM roles for the cluster and the nodes. The AWS identity we
use must therefore be allowed to create IAM roles, or at least to pass existing
ones (see [Restricted IAM permissions](#restricted-iam-permissions)).

We use `us-east-2` throughout. Any region that offers the instance type below
works:

```bash
export AWS_REGION=us-east-2
```

## Nodes with nested virtualization

EC2 exposes nested virtualization as a CPU option of the instance. It is
[available only on Intel instances](https://docs.aws.amazon.com/AWSEC2/latest/UserGuide/amazon-ec2-nested-virtualization.html),
from the 7th and 8th generation families, such as `c7i`, `m7i`, `r7i`, `c8i`,
`m8i` and `r8i`. We can list the supported types of a region
with:

```console
$ aws ec2 describe-instance-types \
    --filters Name=processor-info.supported-features,Values=nested-virtualization \
    --query 'InstanceTypes[].InstanceType' --output text
```

`eksctl` has no field for this CPU option, so we set it in an EC2 launch
template. A managed node group that uses a launch template takes the instance
type and the disk from the template as well:

```bash
cat > urunc-nodes.json <<'EOF'
{
  "InstanceType": "m8i.large",
  "CpuOptions": {"NestedVirtualization": "enabled"},
  "BlockDeviceMappings": [
    {"DeviceName": "/dev/xvda", "Ebs": {"VolumeSize": 50, "VolumeType": "gp3"}}
  ]
}
EOF
```

```console
$ aws ec2 create-launch-template \
    --launch-template-name urunc-tutorial-nodes \
    --launch-template-data file://urunc-nodes.json \
    --query 'LaunchTemplate.LaunchTemplateId' --output text
lt-0119751f4ce0ac8a9
```

## Create the cluster

The whole cluster fits in one `eksctl` configuration file. `eksctl` creates the
VPC, the IAM roles, the control plane and a managed node group with two nodes.
Replace the launch template ID with the one from the previous step:

```yaml title="cluster.yaml"
apiVersion: eksctl.io/v1alpha5
kind: ClusterConfig

metadata:
  name: urunc-tutorial
  region: us-east-2
  version: "[[ versions.kubernetes ]]"

autoModeConfig:
  enabled: false

managedNodeGroups:
  - name: nested-virt
    amiFamily: AmazonLinux2023
    desiredCapacity: 2
    launchTemplate:
      id: lt-0119751f4ce0ac8a9
```

We disable EKS Auto Mode explicitly, since `urunc` needs a node group where
we can install a runtime.

The nodes do not need public IP addresses. With `privateNetworking: true` in
the node group, `eksctl` places them in the private subnets of the VPC. We
have not tried this option, and the outputs below come from nodes with
public addresses.

Creating the cluster took about 15 minutes in our run:

```console
$ eksctl create cluster -f cluster.yaml
[ℹ]  eksctl version 0.234.0
[ℹ]  using region us-east-2
[ℹ]  using Kubernetes version 1.37
[ℹ]  creating EKS cluster "urunc-tutorial" in "us-east-2" region with managed nodes
[ℹ]  default addons metrics-server, vpc-cni, kube-proxy, coredns were not specified, will install them as EKS addons
[...]
[✔]  created 1 managed nodegroup(s) in cluster "urunc-tutorial"
[✔]  EKS cluster "urunc-tutorial" in "us-east-2" region is ready
```

`eksctl` also adds the cluster to our kubeconfig:

```console
$ kubectl get nodes -o wide
NAME                                          STATUS   ROLES    AGE   VERSION               INTERNAL-IP     EXTERNAL-IP     OS-IMAGE                        KERNEL-VERSION                            CONTAINER-RUNTIME
ip-192-168-7-58.us-east-2.compute.internal    Ready    <none>   56s   v1.37.3-eks-ea69a9e   192.168.7.58    3.138.111.217   Amazon Linux 2023.12.20261209   6.18.65-133.194.amzn2023.x86_64 (amd64)   containerd://2.3.7+unknown
ip-192-168-77-40.us-east-2.compute.internal   Ready    <none>   56s   v1.37.3-eks-ea69a9e   192.168.77.40   3.21.204.147    Amazon Linux 2023.12.20261209   6.18.65-133.194.amzn2023.x86_64 (amd64)   containerd://2.3.7+unknown
```

Before going further, we check that the nodes have KVM. `kubectl debug` starts
a pod on the node with the host filesystem under `/host`:

```console
$ NODE=$(kubectl get nodes -o jsonpath='{.items[0].metadata.name}')
$ kubectl debug node/$NODE -it --profile=general --image=busybox:1.37 -- ls -l /host/dev/kvm
crw-rw-rw-    1 root     36         10, 232 Dec 11 18:40 /host/dev/kvm
$ kubectl delete pod -l app.kubernetes.io/managed-by=kubectl-debug
```

If `/dev/kvm` is missing, the instance type does not support nested
virtualization, or the launch template did not reach the node group.

## Let the guests reach their gateway

EKS uses the [Amazon VPC CNI](https://github.com/aws/amazon-vpc-cni-k8s). It
gives every pod a VPC address and a default route through `169.254.1.1`. That
gateway does not exist on the node. The CNI writes a permanent neighbor entry
for it inside the pod network namespace, with the MAC address of the host side
of the pod's veth.

`urunc` redirects the traffic of the pod interface to the VM. The guest gets the
pod IP and the gateway, but it does not see the neighbor entry of the network
namespace. It sends its own ARP request for `169.254.1.1`, and nothing on the
node answers it. The guest can receive packets, but it cannot reply.

We can watch this on the node, with a `urunc` pod running. A debug pod, like
the one of the KVM check, shares the network namespace of the node. This time
it needs an image with `tcpdump` and the `sysadmin` profile, which makes the
pod privileged. On the host side of the veth of the `urunc` pod we see:

```console
$ kubectl debug node/$NODE -it --profile=sysadmin --image=nicolaka/netshoot
# tcpdump -n -e -i eni9297e8aba76 arp
18:44:32.962708 76:c1:e5:ea:ea:11 > ff:ff:ff:ff:ff:ff, ethertype ARP (0x0806), length 42: Request who-has 169.254.1.1 tell 192.168.81.133, length 28
18:44:33.574135 76:c1:e5:ea:ea:11 > ff:ff:ff:ff:ff:ff, ethertype ARP (0x0806), length 42: Request who-has 169.254.1.1 tell 192.168.81.133, length 28
18:44:34.574881 76:c1:e5:ea:ea:11 > ff:ff:ff:ff:ff:ff, ethertype ARP (0x0806), length 42: Request who-has 169.254.1.1 tell 192.168.81.133, length 28
```

A debug pod stays in the cluster after it exits, so we delete it as before:

```console
$ kubectl delete pod -l app.kubernetes.io/managed-by=kubectl-debug
```

With proxy ARP enabled on that interface, the node answers with the MAC address
of the veth. [Calico](https://docs.tigera.io/calico/latest/reference/faq)
uses the same gateway address and answers it the same way. The
following DaemonSet turns proxy ARP on for the veths of all pods. It sets the
default for new interfaces and updates the existing VPC CNI veths (`eni*`).
The default applies to every interface that the node creates later, not only
to pod veths. Deleting the DaemonSet does not reset it; replacing the node
does:

```yaml title="proxy-arp.yaml"
apiVersion: apps/v1
kind: DaemonSet
metadata:
  name: urunc-proxy-arp
  namespace: kube-system
spec:
  selector:
    matchLabels:
      name: urunc-proxy-arp
  template:
    metadata:
      labels:
        name: urunc-proxy-arp
    spec:
      hostNetwork: true
      initContainers:
      - name: sysctl
        image: busybox:1.37
        securityContext:
          privileged: true
        command:
        - sh
        - -c
        - |
          sysctl -w net.ipv4.conf.default.proxy_arp=1
          for f in /proc/sys/net/ipv4/conf/eni*/proxy_arp; do
            [ -e "$f" ] && echo 1 > "$f"
          done
          true
      containers:
      - name: pause
        image: registry.k8s.io/pause:3.10
```

```console
$ kubectl apply -f proxy-arp.yaml
daemonset.apps/urunc-proxy-arp created
```

## Install urunc

[`urunc-deploy`](How-to-urunc-on-k8s.md#urunc-deploy) is a DaemonSet that
installs `urunc`, its configuration and the supported monitors on every node.
It then adds `urunc` to the containerd configuration of the node and reloads
containerd. The `urunc` RuntimeClass lets pods ask for it:

```console
$ R=https://raw.githubusercontent.com/urunc-dev/urunc/main/deployment/urunc-deploy
$ kubectl apply -f $R/urunc-rbac/urunc-rbac.yaml
serviceaccount/urunc-deploy-sa created
clusterrole.rbac.authorization.k8s.io/urunc-deploy-role created
clusterrolebinding.rbac.authorization.k8s.io/urunc-deploy-rb created
$ kubectl apply -f $R/urunc-deploy/base/urunc-deploy.yaml
daemonset.apps/urunc-deploy created
$ kubectl apply -f $R/runtimeclasses/runtimeclass.yaml
runtimeclass.node.k8s.io/urunc created
```

These manifests install the latest build of `urunc`. To install a release
instead, change the image tag of the DaemonSet, e.g. to
`ghcr.io/urunc-dev/urunc/urunc-deploy:0.8.2`.

When `urunc-deploy` is done, it labels the node with
`urunc.io/urunc-runtime=true`. We can wait for that and read the log of one
of the pods:

```console
$ kubectl wait node --all --timeout=300s \
    --for=jsonpath='{.metadata.labels.urunc\.io/urunc-runtime}'=true
$ kubectl logs -n kube-system -l name=urunc-deploy --tail=-1
[...]
copying urunc artifacts onto host
Installing hypervisors: firecracker cloud-hypervisor qemu solo5-hvt solo5-spt hluk
Installing firecracker
Installing cloud-hypervisor
Installing qemu
Installing solo5-hvt
Installing solo5-spt
Installing hluk
Installing urunc configuration file
No urunc configuration overrides set; keeping the shipped defaults
urunc configuration file installed at /etc/urunc/config.toml
Add urunc as a supported runtime for containerd
Containerd conf file: /etc/containerd/config.toml
Plugin ID: "io.containerd.cri.v1.runtime"
Once again, configuration file is /host/etc/containerd/config.d/urunc-deploy.toml
reloading containerd
node/ip-192-168-77-40.us-east-2.compute.internal labeled
urunc-deploy completed successfully
```

## Run NGINX in a unikernel

Let us consider an NGINX Unikraft unikernel on QEMU. The only difference from
a usual Deployment is `runtimeClassName: urunc`:

```yaml title="nginx-unikraft-qemu.yaml"
apiVersion: apps/v1
kind: Deployment
metadata:
  name: nginx-unikraft-qemu
spec:
  replicas: 1
  selector:
    matchLabels:
      app: nginx-unikraft-qemu
  template:
    metadata:
      labels:
        app: nginx-unikraft-qemu
    spec:
      runtimeClassName: urunc
      containers:
      - name: nginx
        image: harbor.nbfc.io/nubificus/urunc/nginx-qemu-unikraft-initrd:latest
        ports:
        - containerPort: 80
---
apiVersion: v1
kind: Service
metadata:
  name: nginx-unikraft-qemu
spec:
  selector:
    app: nginx-unikraft-qemu
  ports:
  - port: 80
    targetPort: 80
```

The image tells `urunc` which monitor and which guest to use, so other guests
only need a different name and image. We ran two more:

| Name                | Image                                                                     | Guest                       |
|---------------------|---------------------------------------------------------------------------|-----------------------------|
| `nginx-unikraft-fc` | `harbor.nbfc.io/nubificus/urunc/nginx-firecracker-unikraft-initrd:latest` | Unikraft on Firecracker     |
| `nginx-linux-clh`   | `ghcr.io/urunc-dev/guest-images/nginx-linux-cloud-hypervisor-raw:latest`  | Linux on Cloud Hypervisor   |

We create their files from the first one:

```console
$ sed 's/nginx-unikraft-qemu/nginx-unikraft-fc/; s/nginx-qemu-unikraft/nginx-firecracker-unikraft/' \
    nginx-unikraft-qemu.yaml > nginx-unikraft-fc.yaml
$ sed 's/nginx-unikraft-qemu/nginx-linux-clh/; s|harbor.nbfc.io/nubificus/urunc/nginx-qemu-unikraft-initrd|ghcr.io/urunc-dev/guest-images/nginx-linux-cloud-hypervisor-raw|' \
    nginx-unikraft-qemu.yaml > nginx-linux-clh.yaml
```

```console
$ kubectl apply -f nginx-unikraft-qemu.yaml -f nginx-unikraft-fc.yaml -f nginx-linux-clh.yaml
deployment.apps/nginx-unikraft-qemu created
service/nginx-unikraft-qemu created
deployment.apps/nginx-unikraft-fc created
service/nginx-unikraft-fc created
deployment.apps/nginx-linux-clh created
service/nginx-linux-clh created
$ kubectl get pods -o wide
NAME                                 READY   STATUS    RESTARTS   AGE   IP               NODE                                          NOMINATED NODE   READINESS GATES
nginx-linux-clh-c4dd65cc9-45pgn      1/1     Running   0          30s   192.168.4.45     ip-192-168-7-58.us-east-2.compute.internal    <none>           <none>
nginx-unikraft-fc-594c7b4c77-hltxb   1/1     Running   0          29s   192.168.95.48    ip-192-168-77-40.us-east-2.compute.internal   <none>           <none>
nginx-unikraft-qemu-f897d749-4xmqh   1/1     Running   0          29s   192.168.22.196   ip-192-168-7-58.us-east-2.compute.internal    <none>           <none>
```

The pod log is the console of the guest:

```console
$ kubectl logs deploy/nginx-unikraft-qemu
[...]
Powered by
o.   .o       _ _               __ _
Oo   Oo  ___ (_) | __ __  __ _ ' _) :_
oO   oO ' _ `| | |/ /  _)' _` | |_|  _)
oOo oOO| | | | |   (| | | (_) |  _) :_
 OoOoO ._, ._:_:_,\_._,  .__,_:_, \___)
      Epimetheus 0.12.0~4c7352c0-custom
[    0.485584] Info: [libukboot] <boot.c @  369> Calling main(3, ['/cntrRootfs/unikernel/app-nginx_kvm-x86_64', '-c', '/nginx/conf/nginx.conf'])
$ kubectl logs deploy/nginx-linux-clh
[...]
2026/12/11 18:45:13 [notice] 37#37: nginx/1.31.8
2026/12/11 18:45:13 [notice] 37#37: OS: Linux 6.18.57-urunc
2026/12/11 18:45:13 [notice] 37#37: start worker processes
```

From any other pod, the Services answer like any other NGINX:

```console
$ kubectl run curl --rm -it --restart=Never --image=curlimages/curl:8.17.0 -- curl -s http://nginx-unikraft-qemu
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

## Clean up

`eksctl` removes the node group, the cluster and the VPC:

```console
$ eksctl delete cluster --name urunc-tutorial --region us-east-2 --wait
```

Then we delete the launch template:

```console
$ aws ec2 delete-launch-template --launch-template-name urunc-tutorial-nodes
```

## Notes

### Arm nodes

The AWS Graviton (Arm) instances do not support
[nested virtualization](https://docs.aws.amazon.com/AWSEC2/latest/UserGuide/amazon-ec2-nested-virtualization.html).
A `.metal` instance gives the node KVM directly, so to run `urunc` on Arm
nodes, use a `.metal` type, such as `c7g.metal`, in a second node group.

The Unikraft images of this tutorial are built for x86_64. With Arm nodes in
the cluster, keep them on the x86 nodes with a `nodeSelector` on
`kubernetes.io/arch: amd64`.

### Restricted IAM permissions

In some accounts we cannot create IAM roles. In that case, an administrator can
create a cluster role and a node role, and allow us to pass them
(`iam:PassRole`). We then give their ARNs to `eksctl`:

```yaml
iam:
  serviceRoleARN: arn:aws:iam::<account>:role/<cluster-role>

managedNodeGroups:
  - name: nested-virt
    iam:
      instanceRoleARN: arn:aws:iam::<account>:role/<node-role>
    [...]
```

The cluster role needs the `AmazonEKSClusterPolicy` managed policy. The node
role needs the `AmazonEKSWorkerNodePolicy`, `AmazonEKS_CNI_Policy` and
`AmazonEC2ContainerRegistryReadOnly` managed policies.
