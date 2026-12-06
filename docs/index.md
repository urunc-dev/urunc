---
title: Unikernels and minimal VMs, as containers
hide:
    - navigation
    - toc
---

<div class="home" markdown>

<section class="home-hero" markdown>
<div class="home-wrap" markdown>
<div class="home-hero__text" markdown>

<p class="home-eyebrow">CNCF Sandbox project</p>

# Every container in its own sandbox

`urunc` is a container runtime that boots each container as a unikernel or a
minimal VM, in about the time of a plain container. Keep the OCI images,
Docker and Kubernetes.
{ .home-lead }

[Get started](getting-started/index.md){ .md-button .md-button--primary }
[What is urunc?](overview.md){ .md-button }

</div>

<!-- The callouts use xlink:href: the instant navigation of the theme
rewrites every [href], which fails on an SVG link. -->
<div class="bp-drawing">
<svg class="bp-svg bp-svg--wide" viewBox="0 34 1120 336" role="group" aria-label="docker, nerdctl and kubectl call containerd, containerd calls urunc, and urunc starts the container: a guest with the application on a unikernel or a minimal kernel, on a monitor, on the Linux kernel and KVM.">
<g aria-hidden="true">
<rect class="bp-l s0" pathLength="1" x="2" y="101" width="116" height="34"/>
<text class="bp-t bp-t--mono bp-t--client s0" x="60" y="118">docker</text>
<rect class="bp-l s0" pathLength="1" x="2" y="157" width="116" height="34"/>
<text class="bp-t bp-t--mono bp-t--client s0" x="60" y="174">nerdctl</text>
<rect class="bp-l s0" pathLength="1" x="2" y="213" width="116" height="34"/>
<text class="bp-t bp-t--mono bp-t--client s0" x="60" y="230">kubectl</text>
<path class="bp-l s1" pathLength="1" d="M118 118H150V230H118"/>
<path class="bp-l s1" pathLength="1" d="M118 174H192"/>
<path class="bp-head s1" d="M190 169l10 5-10 5z"/>
<rect class="bp-l s2" pathLength="1" x="200" y="146" width="150" height="56"/>
<text class="bp-t bp-t--mono s2" x="275" y="174">containerd</text>
<path class="bp-l s3" pathLength="1" d="M350 174H402"/>
<path class="bp-head s3" d="M400 169l10 5-10 5z"/>
<rect class="bp-l bp-key bp-urunc s4" pathLength="1" x="410" y="146" width="130" height="56"/>
<text class="bp-t bp-t--mono bp-t--key s4" x="475" y="174">urunc</text>
<path class="bp-l s5" pathLength="1" d="M540 174H582"/>
<path class="bp-head s5" d="M580 169l10 5-10 5z"/>
<rect class="bp-dash s6" x="590" y="40" width="330" height="268"/>
<text class="bp-lab bp-lab--muted s6" x="606" y="62">CONTAINER</text>
<rect class="bp-l bp-guest s6" pathLength="1" x="610" y="78" width="290" height="142"/>
<text class="bp-lab s6" x="626" y="100">GUEST</text>
<rect class="bp-l bp-fill s7" pathLength="1" x="626" y="114" width="258" height="42"/>
<text class="bp-t bp-t--strong s7" x="755" y="135">Application</text>
<rect class="bp-l s7" pathLength="1" x="626" y="164" width="258" height="40"/>
<text class="bp-t s7" x="755" y="184">Unikernel or minimal kernel</text>
<rect class="bp-l bp-monitor s7" pathLength="1" x="610" y="234" width="290" height="56"/>
<text class="bp-t bp-t--strong s7" x="755" y="262">Monitor</text>
<rect class="bp-l bp-plate s7" pathLength="1" x="560" y="324" width="390" height="40"/>
<text class="bp-t bp-t--mono bp-t--muted s7" x="755" y="344">Linux kernel and KVM</text>
</g>
<a class="bp-co bp-co--sandboxed s8" xlink:href="#sandboxed" aria-label="Sandboxed: a VM boundary around every container">
<rect class="bp-hit" x="892" y="76" width="226" height="54"/>
<path class="bp-lead" pathLength="1" d="M900 98H940"/>
<circle class="bp-dot" cx="900" cy="98" r="4"/>
<text class="bp-lab bp-co__key" x="948" y="94">SANDBOXED</text>
<text class="bp-lab bp-co__val" x="948" y="116">VM boundary</text>
</a>
<a class="bp-co bp-co--fast s8" xlink:href="#fast-and-lightweight" aria-label="Fast and lightweight: answers 30 ms after runc">
<rect class="bp-hit" x="394" y="206" width="162" height="98"/>
<path class="bp-lead" pathLength="1" d="M475 202V248"/>
<circle class="bp-dot" cx="475" cy="202" r="4"/>
<text class="bp-lab bp-co__key bp-mid" x="475" y="268">FAST</text>
<text class="bp-lab bp-co__val bp-mid" x="475" y="290">+30 ms after runc</text>
</a>
<a class="bp-co bp-co--flexible s8" xlink:href="#flexible" aria-label="Flexible: 7 guests and 6 monitors">
<rect class="bp-hit" x="892" y="240" width="226" height="54"/>
<path class="bp-lead" pathLength="1" d="M900 262H940"/>
<circle class="bp-dot" cx="900" cy="262" r="4"/>
<text class="bp-lab bp-co__key" x="948" y="258">FLEXIBLE</text>
<text class="bp-lab bp-co__val" x="948" y="280">7 guests, 6 monitors</text>
</a>
</svg>
<svg class="bp-svg bp-svg--tall" viewBox="0 0 360 524" role="group" aria-label="docker, nerdctl and kubectl call containerd, containerd calls urunc, and urunc starts the container: a guest with the application on a unikernel or a minimal kernel, on a monitor, on the Linux kernel and KVM.">
<g aria-hidden="true">
<rect class="bp-l s0" pathLength="1" x="2" y="2" width="76" height="34"/>
<text class="bp-t bp-t--mono bp-t--client s0" x="40" y="19">docker</text>
<rect class="bp-l s0" pathLength="1" x="86" y="2" width="76" height="34"/>
<text class="bp-t bp-t--mono bp-t--client s0" x="124" y="19">nerdctl</text>
<rect class="bp-l s0" pathLength="1" x="170" y="2" width="76" height="34"/>
<text class="bp-t bp-t--mono bp-t--client s0" x="208" y="19">kubectl</text>
<path class="bp-l s1" pathLength="1" d="M40 36V50H208V36"/>
<path class="bp-l s1" pathLength="1" d="M124 36V64"/>
<path class="bp-head s1" d="M119 62l5 10 5-10z"/>
<rect class="bp-l s2" pathLength="1" x="34" y="72" width="180" height="44"/>
<text class="bp-t bp-t--mono s2" x="124" y="94">containerd</text>
<path class="bp-l s3" pathLength="1" d="M124 116V134"/>
<path class="bp-head s3" d="M119 132l5 10 5-10z"/>
<rect class="bp-l bp-key bp-urunc s4" pathLength="1" x="34" y="142" width="180" height="44"/>
<text class="bp-t bp-t--mono bp-t--key s4" x="124" y="164">urunc</text>
<path class="bp-l s5" pathLength="1" d="M124 186V204"/>
<path class="bp-head s5" d="M119 202l5 10 5-10z"/>
<rect class="bp-dash s6" x="4" y="212" width="240" height="254"/>
<text class="bp-lab bp-lab--muted s6" x="16" y="232">CONTAINER</text>
<rect class="bp-l bp-guest s6" pathLength="1" x="16" y="244" width="216" height="134"/>
<text class="bp-lab s6" x="28" y="264">GUEST</text>
<rect class="bp-l bp-fill s7" pathLength="1" x="28" y="276" width="192" height="40"/>
<text class="bp-t bp-t--strong s7" x="124" y="296">Application</text>
<rect class="bp-l s7" pathLength="1" x="28" y="324" width="192" height="42"/>
<text class="bp-t bp-t--small s7" x="124" y="345">Unikernel or minimal kernel</text>
<rect class="bp-l bp-monitor s7" pathLength="1" x="16" y="392" width="216" height="58"/>
<text class="bp-t bp-t--strong s7" x="124" y="421">Monitor</text>
<rect class="bp-l bp-plate s7" pathLength="1" x="0" y="480" width="248" height="40"/>
<text class="bp-t bp-t--mono bp-t--muted s7" x="124" y="500">Linux kernel and KVM</text>
</g>
<a class="bp-co bp-co--fast s8" xlink:href="#fast-and-lightweight" aria-label="Fast and lightweight: answers 30 ms after runc">
<rect class="bp-hit" x="210" y="140" width="148" height="68"/>
<path class="bp-lead" pathLength="1" d="M214 160H254"/>
<circle class="bp-dot" cx="214" cy="160" r="4"/>
<text class="bp-lab bp-co__key" x="262" y="156">FAST</text>
<text class="bp-lab bp-co__val" x="262" y="176">+30 ms</text>
<text class="bp-lab bp-co__val" x="262" y="194">after runc</text>
</a>
<a class="bp-co bp-co--sandboxed s8" xlink:href="#sandboxed" aria-label="Sandboxed: a VM boundary around every container">
<rect class="bp-hit" x="228" y="231" width="130" height="68"/>
<path class="bp-lead" pathLength="1" d="M232 260H254"/>
<circle class="bp-dot" cx="232" cy="260" r="4"/>
<text class="bp-lab bp-co__key" x="262" y="256">SANDBOXED</text>
<text class="bp-lab bp-co__val" x="262" y="276">VM boundary</text>
</a>
<a class="bp-co bp-co--flexible s8" xlink:href="#flexible" aria-label="Flexible: 7 guests and 6 monitors">
<rect class="bp-hit" x="228" y="396" width="130" height="68"/>
<path class="bp-lead" pathLength="1" d="M232 416H254"/>
<circle class="bp-dot" cx="232" cy="416" r="4"/>
<text class="bp-lab bp-co__key" x="262" y="412">FLEXIBLE</text>
<text class="bp-lab bp-co__val" x="262" y="432">7 guests,</text>
<text class="bp-lab bp-co__val" x="262" y="450">6 monitors</text>
</a>
</svg>
</div>

</div>
</section>

<section class="home-sheet" markdown>
<div class="home-wrap" markdown>
<div class="home-run" markdown>

<div class="home-run__head">
<p class="home-run__title">00 / Run it</p>
<h2 id="run-it">Same tools, one flag</h2>
</div>

<div class="home-run__commands">
<div class="tabbed-set tabbed-alternate" data-tabs="1:3">
<input checked="checked" id="run-docker" name="__tabbed_run" type="radio">
<input id="run-nerdctl" name="__tabbed_run" type="radio">
<input id="run-kubernetes" name="__tabbed_run" type="radio">
<div class="tabbed-labels"><label for="run-docker">Docker</label><label for="run-nerdctl">nerdctl</label><label for="run-kubernetes">Kubernetes</label></div>
<div class="tabbed-content">
<div class="tabbed-block">
<div class="language-console highlight"><pre><code><span class="home-hang"><span class="gp">$ </span>docker run --rm -d <span class="home-nowrap"><span class="home-flag">--runtime io.containerd.urunc.v2</span> \</span></span>
<span class="home-hang">    harbor.nbfc.io/<wbr>nubificus/<wbr>urunc/<wbr><span class="home-nowrap">nginx-qemu-unikraft-initrd:latest</span></span>
</code></pre></div>
</div>
<div class="tabbed-block">
<div class="language-console highlight"><pre><code><span class="home-hang"><span class="gp">$ </span>sudo nerdctl run -d <span class="home-nowrap"><span class="home-flag">--runtime io.containerd.urunc.v2</span> \</span></span>
<span class="home-hang">    harbor.nbfc.io/<wbr>nubificus/<wbr>urunc/<wbr><span class="home-nowrap">nginx-qemu-unikraft-initrd:latest</span></span>
</code></pre></div>
</div>
<div class="tabbed-block">
<div class="language-yaml highlight"><pre><code><span class="nt">apiVersion</span>: v1
<span class="nt">kind</span>: Pod
<span class="nt">metadata</span>:
  <span class="nt">name</span>: nginx-urunc
<span class="nt">spec</span>:
  <span class="home-flag"><span class="nt">runtimeClassName</span>: urunc</span>
  <span class="nt">containers</span>:
  - <span class="nt">name</span>: nginx-urunc
<span class="home-hang">    <span class="nt">image</span>: harbor.nbfc.io/<wbr>nubificus/<wbr>urunc/<wbr>nginx-firecracker-unikraft-initrd:latest</span>
</code></pre></div>
</div>
</div>
</div>
</div>

<p class="home-run__note"><span>Note</span> Only the orange part changes. The image is NGINX as a Unikraft unikernel, on QEMU or Firecracker.</p>

<div class="home-run__steps">
<p class="home-run__title" id="home-setup">Set up a host</p>
<ol aria-labelledby="home-setup">
<li><a href="installation/#step-1-install-container-components-and-tools-and-containerd-configuration"><span>containerd, the CNI plugins and nerdctl</span></a></li>
<li><a href="installation/#step-2-install-all-supported-monitors"><span>The monitors, such as QEMU and Firecracker</span></a></li>
<li><a href="installation/#installing-urunc"><span><code>urunc</code> and its containerd shim</span></a></li>
<li><a href="installation/#add-urunc-runtime-to-containerd"><span>The <code>urunc</code> runtime in the containerd config</span></a></li>
<li><a href="installation/#run-example-unikernels"><span>Run an example unikernel</span></a></li>
</ol>
<ul class="home-run__host">
<li><a href="installation/"><span>Host</span><span>Set up a host in 5 steps</span></a></li>
</ul>
</div>

<div class="home-run__alt">
<p class="home-run__title" id="home-guides">Or follow a guide</p>
<ul aria-labelledby="home-guides">
<li><a href="quickstart/#using-docker"><span>Docker</span><span>Docker, QEMU and <code>urunc</code> only</span></a></li>
<li><a href="tutorials/How-to-urunc-on-k8s/"><span>Kubernetes</span><span><code>urunc</code> on a cluster</span></a></li>
</ul>
</div>

</div>
</div>
</section>

<section class="home-section" markdown>
<div class="home-wrap" markdown>

<div class="home-head" markdown>

<p class="home-kicker"><span class="home-kicker__no">01</span>Use cases</p>

## Where a small sandbox pays off

</div>

<div class="grid cards use-cases" markdown>

-   :octicons-shield-lock-24:{ .lg .middle } **AI agents and untrusted code**

    ---

    Unreviewed code runs behind a VM boundary and sees only the files that
    the container shares.

    [:octicons-arrow-right-24: Sandbox an AI agent](tutorials/ai-agent.md)

-   :octicons-zap-24:{ .lg .middle } **Serverless and FaaS**

    ---

    Small guests start fast and need little memory, so functions scale out
    and back to zero.

    [:octicons-arrow-right-24: Knative and urunc](tutorials/knative.md)

-   :octicons-git-branch-24:{ .lg .middle } **CI/CD**

    ---

    A throwaway VM for every build or test job. Jobs stay container images
    in the same pipelines.

    [:octicons-arrow-right-24: Run a container](getting-started/index.md)

-   :octicons-cpu-24:{ .lg .middle } **Edge and small devices**

    ---

    Hundreds of sandboxes fit on a single board, such as a Raspberry Pi 5.

    [:octicons-arrow-right-24: The density benchmark](benchmarks.md#density-on-a-raspberry-pi)

</div>

Not sure if `urunc` fits? Check the [similar projects](similar-projects.md)
and [when not to use urunc](overview.md#when-not-to-use-urunc).
{ .home-aside }

</div>
</section>

<section class="home-section" markdown>
<div class="home-wrap" markdown>

<div class="home-row" markdown>
<div class="home-row__text" markdown>

<p class="home-kicker"><span class="home-kicker__no">02</span>Sandboxed</p>

## Two walls: the guest and the confined monitor { #sandboxed }

The application runs on its own guest kernel, behind a VM or a software
sandbox. On the host, `urunc` confines the monitor as well: own namespaces and
rootfs, no host libraries by default, a non-root user and seccomp filters.

[:octicons-arrow-right-24: How urunc confines the monitor](overview.md#a-confined-monitor)

</div>
<div class="home-visual" data-fig="Fig. 1 &mdash; Boundaries">
<div class="rings" role="img" aria-label="The application runs inside a guest with its own kernel. The guest runs inside the monitor, which has its own rootfs, a non-root user and seccomp filters. The monitor runs inside the namespaces and cgroups of the container, on the Linux kernel of the host.">
<div class="rings__ring"><span class="rings__label"><b>Host</b> Linux kernel</span>
<div class="rings__ring"><span class="rings__label"><b>Container</b> namespaces and cgroups</span>
<div class="rings__ring"><span class="rings__label"><b>Monitor</b> own rootfs, non-root, seccomp</span>
<div class="rings__ring"><span class="rings__label"><b>Guest</b> a kernel of its own</span>
<div class="rings__core">Application</div>
</div>
</div>
</div>
</div>
</div>
</div>
</div>

<div class="home-row" markdown>
<div class="home-row__text" markdown>

<p class="home-kicker"><span class="home-kicker__no">03</span>Fast and lightweight</p>

## Starts like a container, and stays as small { #fast-and-lightweight }

The monitor is the process of the container: no agent in the guest, no helper
process on the host. NGINX in a Linux guest on Firecracker answers 30 ms after
the same container with `runc`, and a Raspberry Pi 5 ran up to 430 pods, each
in its own sandbox.

[:octicons-arrow-right-24: See the benchmarks](benchmarks.md)

</div>
<div class="home-visual" data-fig="Fig. 2 &mdash; Time to answer">
<div class="bars" role="img" aria-label="Median time from nerdctl run until NGINX answers: 410 ms with runc, 440 ms with urunc and a Linux guest on Firecracker, 457 ms with urunc and a Unikraft guest on Firecracker.">
<p class="bars__title">Time until NGINX answers</p>
<div class="bars__row"><span class="bars__name"><code>runc</code><small>plain container</small></span><span class="bars__track"><span class="bars__fill bars__fill--base" style="--value: 410"></span></span><span class="bars__value">410 ms</span></div>
<div class="bars__row"><span class="bars__name"><code>urunc</code><small>Linux on Firecracker</small></span><span class="bars__track"><span class="bars__fill" style="--value: 440"></span></span><span class="bars__value">440 ms</span></div>
<div class="bars__row"><span class="bars__name"><code>urunc</code><small>Unikraft on Firecracker</small></span><span class="bars__track"><span class="bars__fill" style="--value: 457"></span></span><span class="bars__value">457 ms</span></div>
</div>
<p class="matrix__label bars__kicker">Density</p>
<a class="bars__more" href="benchmarks/#density-on-a-raspberry-pi"><span class="bars__name"><b>Raspberry Pi 5</b><small>8 GB of RAM, K3s</small></span><span class="bars__fact">Up to 430 pods with Rumprun guests over <span class="home-nowrap">Solo5-spt</span></span><span class="bars__go" aria-hidden="true">&rarr;</span></a>
<p class="home-visual__note">Median of 10 runs, from <code>nerdctl run</code> to the first HTTP answer. <a href="benchmarks/#time-to-the-first-response">Setup and method</a>.</p>
</div>
</div>

<div class="home-row" markdown>
<div class="home-row__text" markdown>

<p class="home-kicker"><span class="home-kicker__no">04</span>Flexible</p>

## Your guest and your monitor, per container { #flexible }

Two annotations of the image name the guest and the monitor. So one node runs
a Unikraft unikernel on Firecracker next to an unmodified container image over
Linux on QEMU. New guests and monitors plug in behind
two small interfaces, on x86_64 and aarch64.

[:octicons-arrow-right-24: See the supported platforms](supported-platforms.md)

</div>
<div class="home-visual" data-fig="Fig. 3 &mdash; Guest and monitor">
<div class="matrix picker">
<p class="matrix__label" id="picker-guests">Pick a guest</p>
<div class="pills" role="group" aria-labelledby="picker-guests">
<button class="pill" type="button" aria-pressed="true" data-guest="unikraft" data-monitors="qemu firecracker hyperlight-unikraft" data-images="qemu=nginx-qemu-unikraft-initrd firecracker=nginx-firecracker-unikraft-initrd hyperlight-unikraft=hello-hyperlight-unikraft" data-samples="Sample-images/#unikraft" data-href="unikernel-support/#unikraft">Unikraft</button>
<button class="pill" type="button" aria-pressed="false" data-guest="mirage" data-monitors="qemu hvt spt" data-images="qemu=net-qemu-mirage hvt=net-hvt-mirage spt=net-spt-mirage" data-samples="Sample-images/#mirageos" data-href="unikernel-support/#mirage">MirageOS</button>
<button class="pill" type="button" aria-pressed="false" data-guest="rumprun" data-monitors="hvt spt" data-images="hvt=nginx-hvt-rumprun-block spt=nginx-spt-rumprun-block" data-samples="Sample-images/#rumprun" data-href="unikernel-support/#rumprun">Rumprun</button>
<button class="pill" type="button" aria-pressed="false" data-guest="hermit" data-monitors="qemu" data-images="qemu=hello-world-qemu-hermit-initrd" data-samples="Sample-images/#hermit" data-href="unikernel-support/#hermit">Hermit</button>
<button class="pill" type="button" aria-pressed="false" data-guest="mewz" data-monitors="qemu" data-images="qemu=hello-qemu-mewz" data-samples="Sample-images/#mewz" data-href="unikernel-support/#mewz">Mewz</button>
<button class="pill" type="button" aria-pressed="false" data-guest="linux" data-monitors="qemu firecracker cloud-hypervisor" data-images="qemu=redis-linux-qemu-block firecracker=redis-linux-firecracker-block cloud-hypervisor=nginx-linux-cloud-hypervisor-raw" data-samples="Sample-images/#linux" data-href="unikernel-support/#linux">Linux</button>
<button class="pill" type="button" aria-pressed="false" data-guest="freebsd" data-monitors="qemu firecracker" data-images="qemu=caddy-qemu-freebsd-block firecracker=caddy-firecracker-freebsd-block" data-samples="Sample-images/#freebsd" data-href="unikernel-support/#freebsd">FreeBSD</button>
</div>
<p class="matrix__label" id="picker-monitors">Pick a monitor</p>
<div class="pills" role="group" aria-labelledby="picker-monitors">
<button class="pill" type="button" aria-pressed="false" data-monitor="qemu" data-href="hypervisor-support/#qemu">QEMU</button>
<button class="pill" type="button" aria-pressed="true" data-monitor="firecracker" data-href="hypervisor-support/#aws-firecracker">Firecracker</button>
<button class="pill pill--off" type="button" aria-pressed="false" data-monitor="cloud-hypervisor" data-href="hypervisor-support/#cloud-hypervisor">Cloud Hypervisor</button>
<button class="pill" type="button" aria-pressed="false" data-monitor="hyperlight-unikraft" data-href="hypervisor-support/#hyperlight">Hyperlight</button>
<button class="pill pill--off" type="button" aria-pressed="false" data-monitor="hvt" data-href="hypervisor-support/#solo5-hvt">Solo5-hvt</button>
<button class="pill pill--off" type="button" aria-pressed="false" data-monitor="spt" data-href="hypervisor-support/#solo5-spt">Solo5-spt</button>
</div>
<dl class="picker__out" aria-live="polite">
<div><dt>com.urunc.unikernel.<wbr>unikernelType</dt><dd data-out="guest">unikraft</dd></div>
<div><dt>com.urunc.unikernel.<wbr>hypervisor</dt><dd data-out="monitor">firecracker</dd></div>
<div class="picker__image"><dt>sample image</dt><dd><a data-out="image" href="Sample-images/#unikraft">nginx-firecracker-unikraft-initrd</a></dd></div>
</dl>
</div>
<p class="home-visual__note">Dashed pills do not go with the last pick. Read about <a data-out="guest-link" href="unikernel-support/#unikraft">Unikraft</a> and <a data-out="monitor-link" href="hypervisor-support/#aws-firecracker">Firecracker</a>.</p>
</div>
</div>

</div>
</section>

<section class="home-section home-section--figure home-section--flip" markdown>
<div class="home-wrap" markdown>

<div class="home-head" markdown>

<p class="home-kicker"><span class="home-kicker__no">05</span>The same tools</p>

## Fits the stack that runs your containers

`urunc` is an OCI runtime behind containerd. It takes the same images and
registries, and it works with Docker, nerdctl, Kubernetes and Knative, next to
`runc` on the same node.

</div>

<figure class="home-sheet-figure" data-fig="Fig. 4 &mdash; The stack" markdown>
[![Docker, nerdctl and Kubernetes talk to containerd. containerd starts containers with runc and with urunc on the same node. A container of runc is a process on the kernel of the host. Every container of urunc is a guest on a monitor, such as Unikraft on Firecracker, Linux on QEMU or MirageOS on Solo5-hvt.](assets/images/urunc-fit-light.svg#only-light)](assets/images/urunc-fit-light.svg){ .only-wide }
[![Docker, nerdctl and Kubernetes talk to containerd. containerd starts containers with runc and with urunc on the same node. A container of runc is a process on the kernel of the host. Every container of urunc is a guest on a monitor, such as Unikraft on Firecracker, Linux on QEMU or MirageOS on Solo5-hvt.](assets/images/urunc-fit-dark.svg#only-dark)](assets/images/urunc-fit-dark.svg){ .only-wide }
[![Docker, nerdctl and Kubernetes talk to containerd. containerd starts containers with runc and with urunc on the same node. A container of runc is a process on the kernel of the host. Every container of urunc is a guest on a monitor, such as Unikraft on Firecracker, Linux on QEMU or MirageOS on Solo5-hvt.](assets/images/urunc-fit-narrow-light.svg#only-light)](assets/images/urunc-fit-narrow-light.svg){ .only-narrow }
[![Docker, nerdctl and Kubernetes talk to containerd. containerd starts containers with runc and with urunc on the same node. A container of runc is a process on the kernel of the host. Every container of urunc is a guest on a monitor, such as Unikraft on Firecracker, Linux on QEMU or MirageOS on Solo5-hvt.](assets/images/urunc-fit-narrow-dark.svg#only-dark)](assets/images/urunc-fit-narrow-dark.svg){ .only-narrow }
</figure>

[:octicons-arrow-right-24: How it works](design/index.md){ .home-more }

</div>
</section>

<section class="home-section home-section--figure" markdown>
<div class="home-wrap" markdown>

<div class="home-head" markdown>

<p class="home-kicker"><span class="home-kicker__no">06</span>Kubernetes</p>

## Sandbox the workload, keep the sidecars { #kubernetes }

A pod selects `urunc` with its RuntimeClass. `urunc` boots the workload
container in a guest and hands the pause container and the sidecars over to
`runc`. So untrusted code sits behind a guest boundary, and the proxies and
agents of the platform keep working next&nbsp;to&nbsp;it.

</div>

<figure class="home-sheet-figure" data-fig="Fig. 5 &mdash; A pod" markdown>
[![In a pod with the urunc runtime class, the container of the workload runs inside a guest, a VM or a sandbox, and its process on the host is the monitor. The sidecars and the pause container of the pod are plain containers on the kernel of the host. urunc executes the monitor for the workload and hands the other containers over to runc.](assets/images/urunc-pod-simple-light.svg#only-light)](assets/images/urunc-pod-simple-light.svg){ .only-wide }
[![In a pod with the urunc runtime class, the container of the workload runs inside a guest, a VM or a sandbox, and its process on the host is the monitor. The sidecars and the pause container of the pod are plain containers on the kernel of the host. urunc executes the monitor for the workload and hands the other containers over to runc.](assets/images/urunc-pod-simple-dark.svg#only-dark)](assets/images/urunc-pod-simple-dark.svg){ .only-wide }
[![In a pod with the urunc runtime class, the container of the workload runs inside a guest, a VM or a sandbox, and its process on the host is the monitor. The sidecars and the pause container of the pod are plain containers on the kernel of the host. urunc executes the monitor for the workload and hands the other containers over to runc.](assets/images/urunc-pod-simple-narrow-light.svg#only-light)](assets/images/urunc-pod-simple-narrow-light.svg){ .only-narrow }
[![In a pod with the urunc runtime class, the container of the workload runs inside a guest, a VM or a sandbox, and its process on the host is the monitor. The sidecars and the pause container of the pod are plain containers on the kernel of the host. urunc executes the monitor for the workload and hands the other containers over to runc.](assets/images/urunc-pod-simple-narrow-dark.svg#only-dark)](assets/images/urunc-pod-simple-narrow-dark.svg){ .only-narrow }
</figure>

[:octicons-arrow-right-24: Run urunc on Kubernetes](tutorials/How-to-urunc-on-k8s.md){ .home-more }

</div>
</section>

<section class="home-band" markdown>
<div class="home-wrap" markdown>

<div class="home-band__text" markdown>

## Built in the open

`urunc` is a [Cloud Native Computing Foundation](https://cncf.io) sandbox
project.

<ul class="home-links">
<li><a href="https://cloud-native.slack.com/archives/C08V201G35J">Slack</a></li>
<li><a href="community/#community-and-meetings">Monthly meeting</a></li>
<li><a href="https://github.com/urunc-dev/urunc">GitHub</a></li>
<li><a href="developer-guide/contribute/">Contribute</a></li>
<li><a href="https://github.com/orgs/urunc-dev/projects/2">Roadmap</a></li>
<li><a href="community/#publications-and-talks">Talks and papers</a></li>
</ul>

</div>

<a class="home-band__cncf" href="https://cncf.io"><img src="assets/images/cncf-white.svg" width="320" height="61" alt="Cloud Native Computing Foundation"></a>

</div>
</section>

</div>
