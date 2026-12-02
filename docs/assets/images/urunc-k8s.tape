# urunc-deploy and an Nginx unikernel in a kind cluster
#
# URUNC_DEMO_SSH holds the arguments of ssh for the host to record on, e.g.:
#   URUNC_DEMO_SSH=ubuntu@host vhs urunc-k8s.tape
Output urunc-k8s.gif

Set Shell "bash"
Set FontSize 20
Set Width 1420
Set Height 600
Set Padding 24
Set TypingSpeed 45ms
Set CursorBlink false
Set Theme { "name": "urunc", "black": "#001524", "red": "#ff5c57", "green": "#4fb3a5", "yellow": "#ff7d00", "blue": "#4fa3b0", "magenta": "#ffb066", "cyan": "#4fa3b0", "white": "#d7dee4", "brightBlack": "#5e7280", "brightRed": "#ff5c57", "brightGreen": "#4fb3a5", "brightYellow": "#ff7d00", "brightBlue": "#4fa3b0", "brightMagenta": "#ffb066", "brightCyan": "#4fa3b0", "brightWhite": "#fafaff", "background": "#001524", "foreground": "#d7dee4", "selection": "#15616d", "cursor": "#ff7d00" }

Hide
Type "ssh -t $URUNC_DEMO_SSH" Enter
Sleep 6s
Type `export PS1='\[\e[38;2;255;125;0m\]$\[\e[0m\] ' PS2='  '; clear` Enter
Sleep 1s
Show

Hide
Type "export D=https://raw.githubusercontent.com/urunc-dev/urunc/main/deployment/urunc-deploy; clear" Enter
Sleep 1s
Show
Sleep 500ms
Type "kubectl apply -f $D/urunc-rbac/urunc-rbac.yaml -f $D/urunc-deploy/base/urunc-deploy.yaml \" Enter
Type "  -f $D/runtimeclasses/runtimeclass.yaml" Enter
Wait+Screen@20s /runtimeclass.node.k8s.io/
Sleep 1s
Type "kubectl wait --for=jsonpath='{.metadata.labels.urunc\.io/urunc-runtime}'=true node --all" Enter
Wait+Screen@90s /condition met/
Sleep 1s
Type "kubectl run nginx --overrides='{"
Type `"spec":{"runtimeClassName":"urunc"}`
Type "}' \" Enter
Type "  --image=harbor.nbfc.io/nubificus/urunc/nginx-qemu-unikraft-initrd:latest" Enter
Sleep 1s
Type "kubectl wait --for=condition=Ready pod/nginx --timeout=300s" Enter
Wait+Screen@60s /nginx condition met/
Sleep 4s
Type "kubectl get pod nginx -o wide | cut -c-70" Enter
Sleep 3s
Type "kubectl get --raw /api/v1/namespaces/default/pods/nginx:80/proxy/ | grep --color=never title" Enter
Wait+Screen@15s /Hello, world/
Sleep 4s
