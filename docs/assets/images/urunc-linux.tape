# An existing Redis image over a Linux kernel and Qemu, with bunny
#
# URUNC_DEMO_SSH holds the arguments of ssh for the host to record on, e.g.:
#   URUNC_DEMO_SSH=ubuntu@host vhs urunc-linux.tape
Output urunc-linux.gif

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
Type "cd redis; docker rmi -f redis-urunc >/dev/null 2>&1; clear" Enter
Sleep 2s
Show
Sleep 500ms
Type "cat Containerfile" Enter
Sleep 2s
Type "docker build -q -f Containerfile -t redis-urunc ." Enter
Wait+Screen@30s /sha256:/
Sleep 1s
Type "docker run -d --name redis --runtime io.containerd.urunc.v2 redis-urunc" Enter
Sleep 7s
Type "docker logs redis 2>&1 | grep --color=never 'Ready to accept'" Enter
Wait+Screen /connections tcp/
Sleep 1s
Type "redis-cli -h $(docker inspect -f '{{.NetworkSettings.Networks.bridge.IPAddress}}' redis) ping" Enter
Wait+Screen /PONG/
Sleep 1s
Type "ps -o pid,comm -p $(docker inspect -f '{{.State.Pid}}' redis)" Enter
Wait+Screen /qemu/
Sleep 4s
Hide
Type "docker rm -f redis >/dev/null" Enter
Sleep 2s
