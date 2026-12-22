#!/bin/sh
# Packet test for "focus-agent apply" with real nftables in network
# namespaces. Needs root, iproute2, nft and python3; it skips (exit 0) when
# they are missing, and exits 1 on a failed check.
#
#   client c1 (blocked MAC) ─┐
#                            ├─ br-lan ── router ── wan0 ── server
#   client c2 (other MAC)  ──┘   (fw4-like table: forward policy drop)
#
# The router namespace gets a table that mimics fw4 (forward hook at filter
# priority, policy drop, accepting LAN-originated and established traffic),
# so the test also shows that an accept there does not override a reject in
# table inet focus.
set -eu
[ -z "${NETNS_DEBUG:-}" ] || set -x

here=$(cd "$(dirname "$0")" && pwd)
agent="$here/../focus-agent"

skip() {
	echo "SKIP: $*"
	exit 0
}
[ "$(id -u)" = 0 ] || skip "needs root"
for tool in ip nft python3; do
	command -v "$tool" >/dev/null || skip "needs $tool"
done

ns="focus$$"
R=${ns}r
C1=${ns}c1
C2=${ns}c2
S=${ns}s
work=$(mktemp -d)
cleanup() {
	for n in "$R" "$C1" "$C2" "$S"; do ip netns del "$n" 2>/dev/null || true; done
	rm -rf "$work"
}
trap cleanup EXIT INT TERM

for n in "$R" "$C1" "$C2" "$S"; do ip netns add "$n" || skip "cannot create network namespaces"; done
in_ns() {
	n=$1
	shift
	ip netns exec "$n" "$@"
}

for n in "$R" "$C1" "$C2" "$S"; do in_ns "$n" ip link set lo up; done
ip link add lan1 netns "$R" type veth peer name eth0 netns "$C1"
ip link add lan2 netns "$R" type veth peer name eth0 netns "$C2"
ip link add wan0 netns "$R" type veth peer name eth0 netns "$S"
in_ns "$R" ip link add br-lan type bridge
in_ns "$R" ip link set lan1 master br-lan
in_ns "$R" ip link set lan2 master br-lan
for l in lan1 lan2 wan0 br-lan; do in_ns "$R" ip link set "$l" up; done
in_ns "$R" ip addr add 10.20.0.1/24 dev br-lan
in_ns "$R" ip addr add 203.0.113.1/24 dev wan0
in_ns "$R" sysctl -qw net.ipv4.ip_forward=1
in_ns "$C1" ip link set eth0 address 02:00:00:00:00:01
in_ns "$C2" ip link set eth0 address 02:00:00:00:00:02
in_ns "$C1" ip addr add 10.20.0.11/24 dev eth0
in_ns "$C2" ip addr add 10.20.0.12/24 dev eth0
in_ns "$S" ip addr add 203.0.113.10/24 dev eth0
in_ns "$S" ip addr add 203.0.113.11/24 dev eth0
for n in "$C1" "$C2" "$S"; do in_ns "$n" ip link set eth0 up; done
in_ns "$C1" ip route add default via 10.20.0.1
in_ns "$C2" ip route add default via 10.20.0.1
in_ns "$S" ip route add default via 203.0.113.1

in_ns "$R" nft -f - <<'EOF'
table inet fw4 {
	chain forward {
		type filter hook forward priority filter; policy drop;
		ct state established,related accept
		iifname "br-lan" accept
	}
}
EOF

# The server echoes TCP on :8080 and UDP on :8081 on both of its addresses.
cat >"$work/server.py" <<'EOF'
import socket, threading
def tcp():
    s = socket.socket(); s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
    s.bind(("0.0.0.0", 8080)); s.listen(16)
    while True:
        c, _ = s.accept()
        threading.Thread(target=lambda c=c: [c.sendall(d) for d in iter(lambda: c.recv(4096), b"")], daemon=True).start()
def udp():
    s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM); s.bind(("0.0.0.0", 8081))
    while True:
        d, a = s.recvfrom(4096); s.sendto(d, a)
threading.Thread(target=udp, daemon=True).start()
tcp()
EOF
# The client prints one word per check: ok, reset, refused, unreachable or
# timeout. "hold" opens a connection, signals readiness through a file and
# then uses it again once a second file appears.
cat >"$work/client.py" <<'EOF'
import errno, os, socket, sys, time
def word(e):
    if isinstance(e, socket.timeout): return "timeout"
    if isinstance(e, ConnectionResetError): return "reset"
    if isinstance(e, ConnectionRefusedError): return "refused"
    if isinstance(e, BrokenPipeError): return "reset"
    if isinstance(e, OSError) and e.errno in (errno.EHOSTUNREACH, errno.ENETUNREACH, errno.EACCES): return "unreachable"
    return "error:" + repr(e)
mode, host = sys.argv[1], sys.argv[2]
try:
    if mode == "tcp":
        start = time.monotonic()
        s = socket.create_connection((host, 8080), timeout=3)
        s.sendall(b"x"); assert s.recv(1) == b"x"
        print("ok")
    elif mode == "udp":
        s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM); s.settimeout(3)
        s.connect((host, 8081))
        for _ in range(3):
            s.send(b"x")
            try:
                s.recv(16); print("ok"); break
            except socket.timeout:
                continue
        else:
            print("timeout")
    elif mode == "hold":
        ready, go = sys.argv[3], sys.argv[4]
        s = socket.create_connection((host, 8080), timeout=3)
        s.sendall(b"x"); assert s.recv(1) == b"x"
        open(ready, "w").close()
        while not os.path.exists(go): time.sleep(0.05)
        s.settimeout(3)
        for _ in range(3):
            s.sendall(b"y"); s.recv(1); time.sleep(0.2)
        print("ok")
except Exception as e:
    print(word(e))
EOF
in_ns "$S" python3 "$work/server.py" >/dev/null 2>&1 &
server=$!
trap 'kill $server 2>/dev/null || true; cleanup' EXIT INT TERM
sleep 0.5

failures=0
tests=0
check() {
	tests=$((tests + 1))
	if [ "$2" != "$3" ]; then
		echo "FAIL: $1: got $2, want $3" >&2
		failures=$((failures + 1))
	fi
}
client() { in_ns "$1" python3 "$work/client.py" "$2" "$3" "${4:-}" "${5:-}"; }
agent_apply() { in_ns "$R" env FOCUS_STATE="$work/state" sh "$agent" apply; }

check "baseline tcp" "$(client "$C1" tcp 203.0.113.10)" ok
check "baseline udp" "$(client "$C1" udp 203.0.113.10)" ok

# An open connection from before the block.
rm -f "$work/ready" "$work/go"
client "$C1" hold 203.0.113.10 "$work/ready" "$work/go" >"$work/held" &
holder=$!
while [ ! -e "$work/ready" ]; do sleep 0.05; done

printf 'focus-apply 1\nlan 02:00:00:00:00:01 203.0.113.10 3\nend\n' | agent_apply >"$work/out"
check "apply output" "$(tail -n 1 "$work/out")" "applied 1 0"

touch "$work/go"
wait "$holder" || true
check "open connection is cut" "$(cat "$work/held")" reset
start=$(date +%s)
check "new tcp is reset" "$(client "$C1" tcp 203.0.113.10)" refused
check "udp gets icmp" "$(client "$C1" udp 203.0.113.10)" unreachable
[ $(($(date +%s) - start)) -le 2 ] || check "rejects are fast" slow fast
check "other destination open" "$(client "$C1" tcp 203.0.113.11)" ok
check "other device open" "$(client "$C2" tcp 203.0.113.10)" ok
check "fw4 table untouched" "$(in_ns "$R" nft list chain inet fw4 forward | grep -c 'policy drop')" 1

# The element times out on the router without any further apply.
sleep 4
check "block ends by itself" "$(client "$C1" tcp 203.0.113.10)" ok
check "empty sets stay until the next apply" "$(in_ns "$R" nft list tables | grep -c 'inet focus')" 1

printf 'focus-apply 1\nlan 02:00:00:00:00:01 203.0.113.10 60\nend\n' | agent_apply >/dev/null
check "blocked again" "$(client "$C1" tcp 203.0.113.10)" refused
# An invalid input changes nothing.
set +e
printf 'focus-apply 1\nlan 02:00:00:00:00:01 203.0.113.11 60\nlan 02:00:00:00:00:01 10.20.0.1 60\nend\n' | agent_apply >/dev/null 2>&1
status=$?
set -e
check "invalid input exit" "$status" 3
check "still blocked after invalid input" "$(client "$C1" tcp 203.0.113.10)" refused
check "invalid input added nothing" "$(client "$C1" tcp 203.0.113.11)" ok

printf 'focus-apply 1\nend\n' | agent_apply >/dev/null
check "empty state deletes the table" "$(in_ns "$R" nft list tables | grep -c 'inet focus' || true)" 0
check "unblocked" "$(client "$C1" tcp 203.0.113.10)" ok

echo "$tests packet checks, $failures failures"
[ "$failures" -eq 0 ]
