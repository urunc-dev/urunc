# urunc-deploy and an Nginx unikernel in a kind cluster
#
# URUNC_DEMO_SSH holds the arguments of ssh for the host to record on, e.g.:
#   URUNC_DEMO_SSH=ubuntu@host vhs urunc-k8s.tape
Output urunc-k8s.gif

Set Shell "bash"
Set FontSize 20
Set Width 1420
Set Height 900
Set Padding 24
Set TypingSpeed 45ms
Set CursorBlink false
Set Theme { "name": "urunc", "black": "#001524", "red": "#ff5c57", "green": "#4fb3a5", "yellow": "#ff7d00", "blue": "#4fa3b0", "magenta": "#ffb066", "cyan": "#4fa3b0", "white": "#d7dee4", "brightBlack": "#5e7280", "brightRed": "#ff5c57", "brightGreen": "#4fb3a5", "brightYellow": "#ff7d00", "brightBlue": "#4fa3b0", "brightMagenta": "#ffb066", "brightCyan": "#4fa3b0", "brightWhite": "#fafaff", "background": "#001524", "foreground": "#d7dee4", "selection": "#15616d", "cursor": "#ff7d00" }

Hide
Type "ssh -t $URUNC_DEMO_SSH" Enter
Sleep 6s
Type `export PS1='\[\e[38;2;255;125;0m\]$\[\e[0m\] ' PS2='  '; clear` Enter
Sleep 1s
Type "cd ~/k" Enter
Sleep 2s
Type "clear" Enter
Sleep 2s
Show
Sleep 500ms
Type `kubectl apply -f https://raw.githubusercontent.com/urunc-dev/urunc/main/deployment/urunc-deploy/urunc-rbac/urunc-rbac.yaml` Enter
Wait+Screen@90s /created/
Sleep 1s
Type `kubectl apply -f https://raw.githubusercontent.com/urunc-dev/urunc/main/deployment/urunc-deploy/urunc-deploy/base/urunc-deploy.yaml` Enter
Wait+Screen@90s /daemonset/
Sleep 1s
Type `kubectl apply -f https://raw.githubusercontent.com/urunc-dev/urunc/main/deployment/urunc-deploy/runtimeclasses/runtimeclass.yaml` Enter
Wait+Screen@90s /runtimeclass/
Sleep 1s
Type `kubectl wait --for=jsonpath='{.metadata.labels.urunc\.io/urunc-runtime}'=true node --all` Enter
Wait+Screen@90s /condition met/
Sleep 1s
Hide
Type "clear" Enter
Sleep 500ms
Show
Type `cat nginx-urunc.yaml` Enter
Wait+Screen@90s /cpu: 10m/
Sleep 4s
Type `kubectl apply -f nginx-urunc.yaml -f nginx-urunc-svc.yaml` Enter
Wait+Screen@90s /nginx-urunc created/
Sleep 1s
Type `kubectl wait --for=condition=Ready pod/nginx-urunc` Enter
Wait+Screen@90s /condition met/
Sleep 4s
Type `kubectl get pods -o wide` Enter
Wait+Screen@90s /Running/
Sleep 3s
Type `curl http://127.0.0.1:8080` Enter
Wait+Screen@90s /Hello, world/
Sleep 4s
Sleep 2s
Hide
