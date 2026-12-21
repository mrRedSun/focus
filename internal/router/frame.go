package router

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const frameHeader = "@@focus-snapshot 1"

// ErrFrame is wrapped by every frame parse error.
var ErrFrame = errors.New("malformed snapshot frame")

func frameErr(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrFrame, fmt.Sprintf(format, args...))
}

// ParseFrame parses the output of "focus-agent snapshot". The returned
// byte slices alias b.
func ParseFrame(b []byte) (Snapshot, error) {
	var s Snapshot
	line, rest, ok := cutLine(b)
	if !ok || string(line) != frameHeader {
		return s, frameErr("missing header")
	}
	seen := map[string]bool{}
	for {
		line, rest, ok = cutLine(rest)
		if !ok {
			return s, frameErr("missing @@end")
		}
		fields := strings.Fields(string(line))
		if len(fields) == 0 || !strings.HasPrefix(fields[0], "@@") {
			return s, frameErr("expected a section marker, got %.40q", line)
		}
		name := fields[0][2:]
		if name != "querylog" && seen[name] {
			return s, frameErr("duplicate section %s", name)
		}
		seen[name] = true
		var err error
		switch name {
		case "end":
			if len(bytes.TrimSpace(rest)) != 0 {
				return s, frameErr("data after @@end")
			}
			return s, checkComplete(s, seen)
		case "now":
			s.Now, err = parseNow(fields)
		case "leases":
			s.Leases, rest = cutText(rest)
		case "arp":
			s.ARP, rest = cutText(rest)
		case "conntrack":
			s.Conntrack, rest = cutText(rest)
		case "querylog":
			var part QuerylogPart
			part, rest, err = cutQuerylog(fields, rest)
			s.Querylog = append(s.Querylog, part)
		default:
			return s, frameErr("unknown section %s", name)
		}
		if err != nil {
			return s, err
		}
	}
}

func checkComplete(s Snapshot, seen map[string]bool) error {
	for _, name := range []string{"now", "leases", "arp", "conntrack"} {
		if !seen[name] {
			return frameErr("missing section %s", name)
		}
	}
	n := len(s.Querylog)
	if n == 0 || n > 2 || s.Querylog[n-1].Rotated || (n == 2 && !s.Querylog[0].Rotated) {
		return frameErr("expected an optional rotated query log part followed by the current one")
	}
	return nil
}

func parseNow(fields []string) (time.Time, error) {
	if len(fields) != 2 {
		return time.Time{}, frameErr("bad @@now line")
	}
	sec, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil || sec <= 0 {
		return time.Time{}, frameErr("bad @@now value %q", fields[1])
	}
	return time.Unix(sec, 0).UTC(), nil
}

// cutQuerylog parses "@@querylog <part> <inode> <size> <offset> <length>"
// and the <length> bytes plus newline after it.
func cutQuerylog(fields []string, rest []byte) (QuerylogPart, []byte, error) {
	var p QuerylogPart
	if len(fields) != 6 || (fields[1] != "rotated" && fields[1] != "current") {
		return p, rest, frameErr("bad @@querylog header")
	}
	p.Rotated = fields[1] == "rotated"
	var nums [4]int64
	for i, f := range fields[2:] {
		n, err := strconv.ParseInt(f, 10, 64)
		if err != nil || n < 0 {
			return p, rest, frameErr("bad @@querylog number %q", f)
		}
		nums[i] = n
	}
	p.Inode, p.Size, p.Offset = uint64(nums[0]), nums[1], nums[2]
	length := nums[3]
	if length > int64(len(rest))-1 || rest[length] != '\n' {
		return p, rest, frameErr("query log part shorter than its length %d", length)
	}
	p.Data = rest[:length:length]
	return p, rest[length+1:], nil
}

// cutText returns the lines up to the next line starting with "@@".
func cutText(b []byte) (text, rest []byte) {
	pos := 0
	for pos < len(b) {
		if bytes.HasPrefix(b[pos:], []byte("@@")) {
			break
		}
		nl := bytes.IndexByte(b[pos:], '\n')
		if nl < 0 {
			pos = len(b)
			break
		}
		pos += nl + 1
	}
	return b[:pos:pos], b[pos:]
}

func cutLine(b []byte) (line, rest []byte, ok bool) {
	i := bytes.IndexByte(b, '\n')
	if i < 0 {
		return nil, nil, false
	}
	return b[:i], b[i+1:], true
}
