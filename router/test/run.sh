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
	for applet in cat date dd grep head ls mktemp rm tail; do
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
		TMPDIR="$work" $run_shell "$agent" "$@"
}

reset_fixtures() {
	find "$work" -mindepth 1 -maxdepth 1 ! -name bin -exec rm -rf {} +
	cp "$fixtures"/* "$work/"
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
expect_status 2 apply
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

echo "$tests tests, $failures failures (${TEST_SHELL:-sh})"
[ "$failures" -eq 0 ]
