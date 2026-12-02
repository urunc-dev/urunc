# Redis as a Rumprun unikernel over Solo5-hvt, with nerdctl and devmapper
#
# URUNC_DEMO_SSH holds the arguments of ssh for the host to record on, e.g.:
#   URUNC_DEMO_SSH=ubuntu@host vhs urunc-nerdctl.tape
Output urunc-nerdctl.gif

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

Sleep 500ms
Type "sudo nerdctl run -d --name redis --snapshotter devmapper --runtime io.containerd.urunc.v2 \" Enter
Type "  harbor.nbfc.io/nubificus/urunc/redis-hvt-rumprun-raw:latest 2>/dev/null" Enter
Wait+Screen /[0-9a-f]{64}/
Sleep 3s
Type "sudo nerdctl logs redis 2>/dev/null | tail -2" Enter
Wait+Screen /accept connections/
Sleep 2s
Type "redis-cli -h $(sudo nerdctl inspect -f '{{.NetworkSettings.IPAddress}}' redis) ping" Enter
Wait+Screen /PONG/
Sleep 2s
Type "# the snapshot of the container is the block device of the guest" Enter
Type "ps -ww -o args= -p $(sudo nerdctl inspect -f '{{.State.Pid}}' redis) \" Enter
Type "  | grep --color=never -o 'solo5-hvt\|--block[^ ]*'" Enter
Wait+Screen /containerd-pool/
Sleep 4s
Hide
Type "sudo nerdctl rm -f redis >/dev/null 2>&1" Enter
Sleep 2s
