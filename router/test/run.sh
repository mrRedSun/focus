#!/bin/sh
# Tests for router/focus-agent against synthetic fixtures.
#
#   router/test/run.sh                 run the agent with /bin/sh
#   TEST_SHELL=busybox router/test/run.sh
#                                      run it with "busybox sh" and BusyBox
#                                      applets (ls, tail, head, grep, ...)
set -eu

here=$(cd "$(dirname "$0")" && pwd)
agent="$here/../focus-agent"
fixtures="$here/fixtures"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT INT TERM

case ${TEST_SHELL:-sh} in
busybox)
	# Put BusyBox applets first in PATH so the agent uses them, as on the router.
	mkdir "$work/bin"
	for applet in awk cat date dd grep head ln ls mkdir mktemp readlink rm tail wc; do
		ln -s "$(command -v busybox)" "$work/bin/$applet"
	done
	PATH="$work/bin:$PATH"
	run_shell="busybox sh"
	;;
sh) run_shell="sh" ;;
*)
	echo "unknown TEST_SHELL ${TEST_SHELL}" >&2
	exit 2
	;;
esac

failures=0
tests=0

fail() {
	echo "FAIL: $current: $*" >&2
	failures=$((failures + 1))
}

agent_run() {
	# shellcheck disable=SC2086 # run_shell may be "busybox sh"
	FOCUS_LEASES="$work/dhcp.leases" FOCUS_ARP="$work/arp" \
		FOCUS_CONNTRACK="$work/nf_conntrack" FOCUS_QUERYLOG="$work/querylog.json" \
		FOCUS_NFT="$work/fake/nft" FOCUS_IP="$work/fake/ip" FOCUS_STATE="$work/state" \
		TMPDIR="$work" $run_shell "$agent" "$@"
}

# The fake nft keeps a copy of each script it is given and fails when
# $work/nft-fails exists; the fake ip reports the router's addresses.
make_fakes() {
	mkdir -p "$work/fake"
	cat >"$work/fake/nft" <<FAKE
#!/bin/sh
[ "\$1" = -f ] || exit 9
echo call >>"$work/nft-calls"
cat "\$2" >"$work/applied.nft"
if [ -e "$work/nft-fails" ]; then echo "Error: synthetic failure" >&2; exit 1; fi
FAKE
	cat >"$work/fake/ip" <<FAKE
#!/bin/sh
[ -e "$work/ip-fails" ] && exit 1
echo "1: lo    inet 127.0.0.1/8 scope host lo"
echo "4: wan    inet 198.51.100.2/24 brd 198.51.100.255 scope global wan"
echo "5: br-lan    inet 10.20.0.1/24 brd 10.20.0.255 scope global br-lan"
FAKE
	chmod +x "$work/fake/nft" "$work/fake/ip"
}

reset_fixtures() {
	find "$work" -mindepth 1 -maxdepth 1 ! -name bin -exec rm -rf {} +
	cp "$fixtures"/* "$work/"
	make_fakes
}

# shellcheck disable=SC2046 # split ls columns
inode_of() { set -- $(ls -i "$1") && echo "$1"; }
# shellcheck disable=SC2046
size_of() { set -- $(ls -ln "$1") && echo "$5"; }

# expect_status <want> <args...>
expect_status() {
	want=$1
	shift
	set +e
	agent_run "$@" >"$work/out" 2>"$work/err"
	got=$?
	set -e
	[ "$got" = "$want" ] || fail "exit $got, want $want (args: $*)"
}

# section <name> prints the lines between "@@<name>" and the next marker.
section() {
	awk -v name="@@$1" '
		$1 == name { on = 1; next }
		/^@@/ { on = 0 }
		on' "$work/out"
}

# querylog_header <part> prints the header fields after "@@querylog <part>".
querylog_header() {
	grep "^@@querylog $1 " "$work/out" | cut -d' ' -f3-
}

begin() {
	current=$1
	tests=$((tests + 1))
	reset_fixtures
}

begin "rejects unknown commands"
expect_status 2 status
expect_status 2 apply now
expect_status 2
expect_status 2 snapshot
expect_status 2 snapshot 1
expect_status 2 snapshot 1 2 3
expect_status 2 snapshot x 0
expect_status 2 snapshot 1 -5
expect_status 2 snapshot 1 1234567890123456

begin "rejects extra words in a forced-command request"
SSH_ORIGINAL_COMMAND='snapshot 1 2 ; cat /etc/shadow' expect_status 2 ignored
SSH_ORIGINAL_COMMAND='snapshot * *' expect_status 2 ignored

begin "takes the command from SSH_ORIGINAL_COMMAND"
SSH_ORIGINAL_COMMAND='snapshot 0 0' expect_status 0 apply
head -n 1 "$work/out" | grep -qx '@@focus-snapshot 1' || fail "missing frame header"

begin "frame has every section in order"
expect_status 0 snapshot 0 0
markers=$(grep '^@@' "$work/out" | cut -d' ' -f1 | tr '\n' ' ')
[ "$markers" = "@@focus-snapshot @@now @@leases @@arp @@conntrack @@querylog @@end " ] ||
	fail "markers: $markers"
grep -Eq '^@@now [0-9]+$' "$work/out" || fail "now is not epoch seconds"

begin "copies leases and arp, adding a missing final newline"
expect_status 0 snapshot 0 0
[ "$(section leases | wc -l)" -eq 3 ] || fail "leases lines: $(section leases | wc -l)"
section leases | tail -n 1 | grep -q '02:00:00:00:00:03' || fail "last lease missing"
section arp | diff - "$fixtures/arp" >/dev/null || fail "arp differs from source"

begin "missing leases file gives an empty section"
rm "$work/dhcp.leases"
expect_status 0 snapshot 0 0
[ -z "$(section leases)" ] || fail "leases not empty"

begin "keeps only conntrack lines whose original source is on the LAN or VPN"
expect_status 0 snapshot 0 0
[ "$(section conntrack | wc -l)" -eq 2 ] || fail "conntrack lines: $(section conntrack | wc -l)"
section conntrack | grep -q 'src=203.0.113.50' && fail "kept a WAN-originated flow"
section conntrack | grep -q 'src=127.0.0.1' && fail "kept a loopback flow"
section conntrack | grep -q 'src=10.1.0.2 ' || fail "dropped the VPN flow"

begin "missing conntrack or arp is an error"
rm "$work/nf_conntrack"
expect_status 1 snapshot 0 0
reset_fixtures
rm "$work/arp"
expect_status 1 snapshot 0 0

begin "first call without a cursor sends the whole small file"
expect_status 0 snapshot 0 0
ino=$(inode_of "$work/querylog.json")
size=$(size_of "$work/querylog.json")
[ "$(querylog_header current)" = "$ino $size 0 $size" ] || fail "header: $(querylog_header current)"
section querylog | head -n 2 | diff - "$fixtures/querylog.json" >/dev/null || fail "querylog bytes differ"
grep -q '^@@querylog rotated' "$work/out" && fail "unexpected rotated part"

begin "same inode continues from the offset"
ino=$(inode_of "$work/querylog.json")
size=$(size_of "$work/querylog.json")
first=$(head -n 1 "$work/querylog.json" | wc -c)
expect_status 0 snapshot "$ino" "$first"
[ "$(querylog_header current)" = "$ino $size $first $((size - first))" ] ||
	fail "header: $(querylog_header current)"
section querylog | grep -q 'www.example.net' || fail "second line missing"
section querylog | grep -q 'www.example.org' && fail "first line resent"

begin "cursor at the end sends nothing"
ino=$(inode_of "$work/querylog.json")
size=$(size_of "$work/querylog.json")
expect_status 0 snapshot "$ino" "$size"
[ "$(querylog_header current)" = "$ino $size $size 0" ] || fail "header: $(querylog_header current)"

begin "a partial last line is sent as is"
printf '{"T":"2026-12-21T08:27:00Z","QH":"half' >>"$work/querylog.json"
ino=$(inode_of "$work/querylog.json")
size=$(size_of "$work/querylog.json")
expect_status 0 snapshot "$ino" 0
[ "$(querylog_header current)" = "$ino $size 0 $size" ] || fail "header: $(querylog_header current)"
grep -qx '{"T":"2026-12-21T08:27:00Z","QH":"half' "$work/out" || fail "partial line not terminated by the frame newline"
tail -n 1 "$work/out" | grep -qx '@@end' || fail "end marker not on its own line"

begin "truncated file restarts at zero"
ino=$(inode_of "$work/querylog.json")
size=$(size_of "$work/querylog.json")
expect_status 0 snapshot "$ino" $((size + 100))
[ "$(querylog_header current)" = "$ino $size 0 $size" ] || fail "header: $(querylog_header current)"

begin "rotation sends the unread tail of the old file, then the new file"
old_ino=$(inode_of "$work/querylog.json")
old_size=$(size_of "$work/querylog.json")
first=$(head -n 1 "$work/querylog.json" | wc -c)
mv "$work/querylog.json" "$work/querylog.json.1"
echo '{"T":"2026-12-21T09:00:00Z","QH":"new.example.com","QT":"A","IP":"10.20.0.20"}' >"$work/querylog.json"
new_ino=$(inode_of "$work/querylog.json")
new_size=$(size_of "$work/querylog.json")
expect_status 0 snapshot "$old_ino" "$first"
[ "$(querylog_header rotated)" = "$old_ino $old_size $first $((old_size - first))" ] ||
	fail "rotated header: $(querylog_header rotated)"
[ "$(querylog_header current)" = "$new_ino $new_size 0 $new_size" ] ||
	fail "current header: $(querylog_header current)"
order=$(grep -o -e 'www.example.net' -e 'new.example.com' "$work/out" | tr '\n' ' ')
[ "$order" = "www.example.net new.example.com " ] || fail "order: $order"

begin "rotation twice loses the old cursor and starts the new file at zero"
mv "$work/querylog.json" "$work/querylog.json.1"
echo '{"QH":"newer.example.com"}' >"$work/querylog.json"
new_ino=$(inode_of "$work/querylog.json")
new_size=$(size_of "$work/querylog.json")
expect_status 0 snapshot 999999 10
grep -q '^@@querylog rotated' "$work/out" && fail "sent an unrelated rotated file"
[ "$(querylog_header current)" = "$new_ino $new_size 0 $new_size" ] || fail "header: $(querylog_header current)"

begin "missing query log gives an empty part"
rm "$work/querylog.json"
expect_status 0 snapshot 0 0
[ "$(querylog_header current)" = "0 0 0 0" ] || fail "header: $(querylog_header current)"

cap=8388608
# big_querylog writes a little over 9 MiB of complete lines.
big_querylog() {
	awk 'BEGIN {
		l = "{\"T\":\"2026-12-21T08:00:00Z\",\"QH\":\"filler.example.com\",\"QT\":\"A\",\"IP\":\"10.20.0.20\"}"
		for (i = 0; i < 115000; i++) print l
	}' >"$1"
}

begin "query log reads are capped at 8 MiB"
big_querylog "$work/querylog.json"
ino=$(inode_of "$work/querylog.json")
size=$(size_of "$work/querylog.json")
[ "$size" -gt "$cap" ] || fail "fixture too small: $size"
expect_status 0 snapshot "$ino" 0
[ "$(querylog_header current)" = "$ino $size 0 $cap" ] || fail "cursor header: $(querylog_header current)"
expect_status 0 snapshot 0 0
[ "$(querylog_header current)" = "$ino $size $((size - cap)) $cap" ] || fail "fresh header: $(querylog_header current)"
[ "$(size_of "$work/out")" -lt $((cap + 4096)) ] || fail "output too large"
ls "$work"/focus-agent.* >/dev/null 2>&1 && fail "temporary file left behind"

begin "cap covers the rotated and current parts together"
big_querylog "$work/querylog.json.1"
ino=$(inode_of "$work/querylog.json.1")
size=$(size_of "$work/querylog.json.1")
cp "$fixtures/querylog.json" "$work/querylog.json"
expect_status 0 snapshot "$ino" 1000
rot_len=$(querylog_header rotated | cut -d' ' -f4)
cur_len=$(querylog_header current | cut -d' ' -f4)
# The old file alone fills the cap; the new file waits for the next call.
[ "$rot_len" -eq "$cap" ] || fail "rotated length $rot_len"
[ "$cur_len" -eq 0 ] || fail "current length $cur_len"

# part_bytes <part> prints the data bytes of that query log part.
part_bytes() {
	ln=$(awk -v p="$1" '$1 == "@@querylog" && $2 == p { print NR; exit }' "$work/out")
	len=$(querylog_header "$1" | cut -d' ' -f4)
	start=$(head -n "$ln" "$work/out" | wc -c | tr -d ' ')
	tail -c "+$((start + 1))" "$work/out" | head -c "$len"
}

# expect_same_bytes <file> <offset> checks that the agent's current part
# for <offset> equals the old non-seeking read: tail -c +N | head -c LIMIT.
expect_same_bytes() {
	ino=$(inode_of "$1")
	size=$(size_of "$1")
	expect_status 0 snapshot "$ino" "$2"
	left=$((size - $2))
	limit=$((left < cap ? left : cap))
	tail -c "+$(($2 + 1))" "$1" | head -c "$limit" >"$work/want"
	part_bytes current >"$work/got"
	[ "$(querylog_header current)" = "$ino $size $2 $limit" ] || fail "offset $2: header $(querylog_header current)"
	cmp -s "$work/want" "$work/got" || fail "offset $2: bytes differ from tail -c +N"
}

begin "seeking read returns the same bytes as tail -c at block edges"
# About 200 kB of distinct lines, not a multiple of the 64 KiB block.
awk 'BEGIN { for (i = 0; i < 2500; i++) printf "{\"n\":%d,\"QH\":\"host-%d.example.com\",\"IP\":\"10.20.0.20\"}\n", i, i * 7 }' >"$work/querylog.json"
size=$(size_of "$work/querylog.json")
for off in 0 1 1000 65535 65536 65537 131071 131072 196608 $((size - 1)) "$size"; do
	[ "$off" -le "$size" ] && expect_same_bytes "$work/querylog.json" "$off"
done

begin "seeking read honours the cap from a mid-block offset"
big_querylog "$work/querylog.json"
expect_same_bytes "$work/querylog.json" $((3 * 65536 + 7))

# --- apply -----------------------------------------------------------------

# apply_with <want-status> <printf format> runs apply on that input.
apply_with() {
	want=$1
	shift
	# shellcheck disable=SC2059 # the input is the format
	printf "$@" >"$work/input"
	expect_status "$want" apply <"$work/input"
}
nft_calls() { if [ -e "$work/nft-calls" ]; then wc -l <"$work/nft-calls" | tr -d ' '; else echo 0; fi; }

begin "apply builds one transaction that replaces the table"
apply_with 0 'focus-apply 1\nlan 02:00:00:00:00:01 203.0.113.10 180\nlan 02:00:00:00:00:01 203.0.113.11 60\nwg 10.99.0.2 203.0.113.10 120\nend\n'
[ "$(cat "$work/out")" = "@@focus-apply 1
applied 2 1" ] || fail "output: $(cat "$work/out")"
[ "$(nft_calls)" = 1 ] || fail "nft calls: $(nft_calls)"
[ "$(head -n 2 "$work/applied.nft" | tr '\n' '|')" = 'table inet focus|delete table inet focus|' ] ||
	fail "script does not start by replacing the table"
grep -q '02:00:00:00:00:01 . 203.0.113.10 timeout 180s' "$work/applied.nft" || fail "lan element missing"
grep -q '10.99.0.2 . 203.0.113.10 timeout 120s' "$work/applied.nft" || fail "wg element missing"
grep -q 'type filter hook forward priority filter - 1; policy accept;' "$work/applied.nft" || fail "base chain missing"
grep -q 'ct direction original ether saddr . ip daddr @lan jump deny' "$work/applied.nft" || fail "lan rule missing"
grep -q 'ct direction original meta iiftype != ether ip saddr . ip daddr @wg jump deny' "$work/applied.nft" || fail "wg rule missing"
grep -q 'meta l4proto tcp reject with tcp reset' "$work/applied.nft" || fail "tcp reset missing"
[ -z "$(find "$work/state" -mindepth 1)" ] || fail "state left behind: $(find "$work/state" -mindepth 1)"

begin "apply with only LAN devices has no WireGuard set or rule"
apply_with 0 'focus-apply 1\nlan 02:00:00:00:00:01 203.0.113.10 5\nend\n'
grep -q '@wg' "$work/applied.nft" && fail "wg rule without wg elements"
[ "$(grep -c 'jump deny' "$work/applied.nft")" = 1 ] || fail "expected one rule"

begin "apply with no elements deletes the table"
apply_with 0 'focus-apply 1\nend\n'
[ "$(tail -n 1 "$work/out")" = "applied 0 0" ] || fail "output: $(cat "$work/out")"
[ "$(cat "$work/applied.nft")" = "table inet focus
delete table inet focus" ] || fail "script: $(cat "$work/applied.nft")"

begin "apply takes the command from SSH_ORIGINAL_COMMAND"
printf 'focus-apply 1\nend\n' >"$work/input"
SSH_ORIGINAL_COMMAND='apply' expect_status 0 ignored <"$work/input"
SSH_ORIGINAL_COMMAND='apply x' expect_status 2 ignored <"$work/input"

# Each of these must be refused as a whole with status 3, without running nft.
begin "apply rejects malformed and hostile input without running nft"
ok='lan 02:00:00:00:00:01 203.0.113.10 60'
while IFS='|' read -r why input; do
	apply_with 3 "$input"
	[ "$(nft_calls)" = 0 ] || fail "$why: nft ran"
	grep -q 'invalid apply input' "$work/err" || fail "$why: message: $(cat "$work/err")"
done <<CASES
empty input|
no header|$ok\\nend\\n
wrong version|focus-apply 2\\nend\\n
header with spaces|focus-apply 1 \\nend\\n
truncated (no end)|focus-apply 1\\n$ok\\n
text after end|focus-apply 1\\nend\\n$ok\\n
blank line|focus-apply 1\\n\\nend\\n
carriage return|focus-apply 1\\r\\nend\\r\\n
tab separated|focus-apply 1\\nlan\\t02:00:00:00:00:01 203.0.113.10 60\\nend\\n
double space|focus-apply 1\\nlan  02:00:00:00:00:01 203.0.113.10 60\\nend\\n
trailing space|focus-apply 1\\n$ok \\nend\\n
extra field|focus-apply 1\\n$ok 1\\nend\\n
missing field|focus-apply 1\\nlan 02:00:00:00:00:01 203.0.113.10\\nend\\n
unknown kind|focus-apply 1\\nip 02:00:00:00:00:01 203.0.113.10 60\\nend\\n
upper-case MAC|focus-apply 1\\nlan 02:00:00:00:00:0A 203.0.113.10 60\\nend\\n
short MAC|focus-apply 1\\nlan 02:00:00:00:01 203.0.113.10 60\\nend\\n
multicast MAC|focus-apply 1\\nlan 01:00:5e:00:00:01 203.0.113.10 60\\nend\\n
broadcast MAC|focus-apply 1\\nlan ff:ff:ff:ff:ff:ff 203.0.113.10 60\\nend\\n
zero MAC|focus-apply 1\\nlan 00:00:00:00:00:00 203.0.113.10 60\\nend\\n
octet over 255|focus-apply 1\\nlan 02:00:00:00:00:01 203.0.113.256 60\\nend\\n
leading zero|focus-apply 1\\nlan 02:00:00:00:00:01 203.0.113.010 60\\nend\\n
CIDR|focus-apply 1\\nlan 02:00:00:00:00:01 203.0.113.0/24 60\\nend\\n
IPv6|focus-apply 1\\nlan 02:00:00:00:00:01 2001:db8::1 60\\nend\\n
private destination|focus-apply 1\\nlan 02:00:00:00:00:01 192.168.1.10 60\\nend\\n
private 172.16/12|focus-apply 1\\nlan 02:00:00:00:00:01 172.20.0.1 60\\nend\\n
shared 100.64/10|focus-apply 1\\nlan 02:00:00:00:00:01 100.100.100.100 60\\nend\\n
loopback|focus-apply 1\\nlan 02:00:00:00:00:01 127.0.0.1 60\\nend\\n
this network|focus-apply 1\\nlan 02:00:00:00:00:01 0.0.0.0 60\\nend\\n
link-local|focus-apply 1\\nlan 02:00:00:00:00:01 169.254.1.1 60\\nend\\n
multicast|focus-apply 1\\nlan 02:00:00:00:00:01 224.0.0.251 60\\nend\\n
broadcast|focus-apply 1\\nlan 02:00:00:00:00:01 255.255.255.255 60\\nend\\n
router WAN address|focus-apply 1\\nlan 02:00:00:00:00:01 198.51.100.2 60\\nend\\n
public tunnel address|focus-apply 1\\nwg 203.0.113.5 203.0.113.10 60\\nend\\n
zero seconds|focus-apply 1\\nlan 02:00:00:00:00:01 203.0.113.10 0\\nend\\n
too many seconds|focus-apply 1\\nlan 02:00:00:00:00:01 203.0.113.10 901\\nend\\n
negative seconds|focus-apply 1\\nlan 02:00:00:00:00:01 203.0.113.10 -5\\nend\\n
seconds with unit|focus-apply 1\\nlan 02:00:00:00:00:01 203.0.113.10 60s\\nend\\n
exponent seconds|focus-apply 1\\nlan 02:00:00:00:00:01 203.0.113.10 1e2\\nend\\n
duplicate element|focus-apply 1\\n$ok\\n$ok\\nend\\n
nft injection|focus-apply 1\\nlan 02:00:00:00:00:01 203.0.113.10 60;flush ruleset\\nend\\n
brace injection|focus-apply 1\\nlan 02:00:00:00:00:01 203.0.113.10} 60\\nend\\n
shell injection|focus-apply 1\\nlan \$(reboot) 203.0.113.10 60\\nend\\n
CASES

begin "apply refuses more than 4096 elements"
awk 'BEGIN { print "focus-apply 1"; for (i = 0; i < 4097; i++) printf "lan 02:00:00:00:%02x:%02x 203.0.113.10 60\n", int(i / 256), i % 256; print "end" }' >"$work/input"
expect_status 3 apply <"$work/input"
[ "$(nft_calls)" = 0 ] || fail "nft ran"
awk 'BEGIN { print "focus-apply 1"; for (i = 0; i < 4096; i++) printf "lan 02:00:00:00:%02x:%02x 203.0.113.10 60\n", int(i / 256), i % 256; print "end" }' >"$work/input"
expect_status 0 apply <"$work/input"
[ "$(tail -n 1 "$work/out")" = "applied 4096 0" ] || fail "4096 elements: $(tail -n 1 "$work/out")"

begin "apply refuses input over 256 KiB"
awk 'BEGIN { print "focus-apply 1"; for (i = 0; i < 9000; i++) print "lan 02:00:00:00:00:01 203.0.113.10 60"; print "end" }' >"$work/input"
expect_status 3 apply <"$work/input"
grep -q 'larger than' "$work/err" || fail "message: $(cat "$work/err")"
[ "$(nft_calls)" = 0 ] || fail "nft ran"

begin "apply reports an nft failure"
touch "$work/nft-fails"
apply_with 4 'focus-apply 1\nlan 02:00:00:00:00:01 203.0.113.10 60\nend\n'
grep -q 'nft failed: Error: synthetic failure' "$work/err" || fail "message: $(cat "$work/err")"
[ -z "$(find "$work/state" -mindepth 1)" ] || fail "state left behind"

begin "apply fails when the router's addresses cannot be read"
touch "$work/ip-fails"
apply_with 4 'focus-apply 1\nend\n'
[ "$(nft_calls)" = 0 ] || fail "nft ran"

begin "apply refuses to overlap a running apply and takes over a stale lock"
mkdir -p "$work/state"
sleep 30 &
sleeper=$!
ln -s "$sleeper" "$work/state/apply.lock"
apply_with 5 'focus-apply 1\nend\n'
[ "$(nft_calls)" = 0 ] || fail "nft ran while locked"
kill "$sleeper"
wait "$sleeper" 2>/dev/null || true
apply_with 0 'focus-apply 1\nend\n'
[ -e "$work/state/apply.lock" ] && fail "lock left behind"
[ "$(nft_calls)" = 1 ] || fail "stale lock not taken over"

echo "$tests tests, $failures failures (${TEST_SHELL:-sh})"
[ "$failures" -eq 0 ]
