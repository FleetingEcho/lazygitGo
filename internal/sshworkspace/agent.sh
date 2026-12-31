# Written by lazygitGo, again whenever it needs to. A coding agent in one of its
# terminals starts this to use the app: it passes what the agent says to a socket
# the app listens on over its own connection, and the answers back.
say() { echo "lazygitGo: $*" >&2; exit 1; }
id=$LAZYGITGO_TERMINAL_ID pid=$PPID
# Not every agent hands its environment on.
while [ -z "$id" ] && [ "${pid:-0}" -gt 1 ] && [ -r "/proc/$pid/environ" ]; do
	id=$(tr '\0' '\n' <"/proc/$pid/environ" 2>/dev/null | sed -n 's/^LAZYGITGO_TERMINAL_ID=//p' | head -n 1)
	pid=$(sed -n 's/^PPid:[^0-9]*//p' "/proc/$pid/status" 2>/dev/null)
done
case $id in '' | *[!0-9A-Za-z]*) say "start the agent in a terminal of lazygitGo" ;; esac
folder=/tmp/lazygitgo-$(id -u)
set -- $(ls -ldn "$folder" 2>/dev/null)
case $1:$3 in drwx------*:"$(id -u)") ;; *) say "the app does not let agents here use it" ;; esac
socket=$folder/$id.mcp
[ -S "$socket" ] || say "the app does not let agents here use it; the user turns it on in Settings > Terminal"
if [ -n "$helper" ] && [ -x "$helper" ]; then
	exec "$helper" connect "$socket"
elif command -v python3 >/dev/null 2>&1; then
	exec python3 -I -c '
import os, socket, sys, threading
app = socket.socket(socket.AF_UNIX)
try:
    app.connect(sys.argv[1])
except OSError:
    sys.exit("lazygitGo: the app is not connected")

def say():
    try:
        while True:
            data = os.read(0, 65536)
            if not data:
                break
            app.sendall(data)
        app.shutdown(socket.SHUT_WR)
    except OSError:
        pass

threading.Thread(target=say, daemon=True).start()
try:
    while True:
        data = app.recv(65536)
        if not data:
            break
        while data:
            data = data[os.write(1, data):]
except OSError:
    pass
os._exit(0)
' "$socket"
elif command -v socat >/dev/null 2>&1; then
	exec socat - "UNIX-CONNECT:$socket"
fi
say "this needs python3 or socat"
