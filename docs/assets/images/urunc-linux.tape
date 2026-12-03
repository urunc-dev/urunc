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
Type "cd ~/redis; docker rm -f redis >/dev/null 2>&1; docker rmi -f redis-urunc >/dev/null 2>&1" Enter
Sleep 2s
Type "clear" Enter
Sleep 2s
Show
Sleep 500ms
Type `cat Containerfile` Enter
Wait+Screen@90s /FROM/
Sleep 2s
Type `docker build -q -f Containerfile -t redis-urunc .` Enter
Wait+Screen@90s /sha256/
Sleep 2s
Type `docker run -d --name redis --runtime io.containerd.urunc.v2 redis-urunc` Enter
Wait+Screen@90s /[0-9a-f]{64}/
Sleep 7s
Type `docker inspect redis | grep IPAddress` Enter
Wait+Screen@90s /172.17/
Sleep 2s
Type `redis-cli -h 172.17.0.2 ping` Enter
Wait+Screen@90s /PONG/
Sleep 2s
Type `ps -C qemu-system-x86_64 -o pid,comm` Enter
Wait+Screen@90s /qemu/
Sleep 4s
Sleep 2s
Hide
Type "docker rm -f redis >/dev/null" Enter
Sleep 2s
