# Nginx as a Unikraft unikernel over Firecracker, with Docker
#
# URUNC_DEMO_SSH holds the arguments of ssh for the host to record on, e.g.:
#   URUNC_DEMO_SSH=ubuntu@host vhs urunc-docker.tape
Output urunc-docker.gif

Set Shell "bash"
Set FontSize 20
Set Width 1120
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
Type "docker rm -f nginx >/dev/null 2>&1" Enter
Sleep 2s
Type "sudo mv /etc/urunc/config.toml /etc/urunc/config.toml.off" Enter
Sleep 2s
Type "clear" Enter
Sleep 2s
Show
Sleep 500ms
Type `docker run -d --name nginx --runtime io.containerd.urunc.v2 \` Enter
Type `harbor.nbfc.io/nubificus/urunc/nginx-firecracker-unikraft-initrd:latest` Enter
Wait+Screen@90s /[0-9a-f]{64}/
Sleep 2s
Type `docker ps --format "table {{.Names}}\t{{.Status}}"` Enter
Wait+Screen@90s /Up/
Sleep 2s
Type `docker inspect nginx | grep IPAddress` Enter
Wait+Screen@90s /172.17/
Sleep 2s
Type `curl 172.17.0.2` Enter
Wait+Screen@90s /Unikraft/
Sleep 3s
Type `# the process of the container is the monitor` Enter
Sleep 300ms
Type `pgrep -a firecracker` Enter
Wait+Screen@90s /firecracker --/
Sleep 4s
Sleep 2s
Hide
Type "docker rm -f nginx >/dev/null" Enter
Sleep 2s
Type "sudo mv /etc/urunc/config.toml.off /etc/urunc/config.toml" Enter
Sleep 2s
