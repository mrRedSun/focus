package router

import "bytes"

// MaxQuerylogLine is the longest query log line kept; a chunk this long
// without a newline is skipped so the cursor cannot get stuck.
const MaxQuerylogLine = 1 << 20

// QuerylogRead is the result of splitting a snapshot's query log parts.
type QuerylogRead struct {
	Lines [][]byte
	// Next is the cursor for the next snapshot call.
	Next Cursor
	// SkippedBytes counts bytes dropped: a partial first line after a jump
	// to an arbitrary offset, or an over-long line.
	SkippedBytes int
}

// QuerylogLines splits the query log parts into complete lines.
//
// aligned is a position known to start a line (the cursor the collector
// last advanced to). A part that starts elsewhere, other than at offset 0,
// begins mid-line, so its first partial line is dropped. A trailing partial
// line of the current file is left for the next call; the rotated file is
// finished, so its last line is kept even without a newline.
func (s Snapshot) QuerylogLines(aligned Cursor) QuerylogRead {
	var r QuerylogRead
	for _, p := range s.Querylog {
		data := p.Data
		start := p.Offset
		if p.Offset != 0 && (Cursor{Inode: p.Inode, Offset: p.Offset}) != aligned {
			nl := bytes.IndexByte(data, '\n')
			if nl < 0 {
				nl = len(data) - 1
			}
			r.SkippedBytes += nl + 1
			data = data[nl+1:]
			start += int64(nl + 1)
		}
		finished := p.Rotated && p.End() >= p.Size
		consumed := len(data)
		if !finished {
			consumed = bytes.LastIndexByte(data, '\n') + 1
			if consumed == 0 && len(data) >= MaxQuerylogLine {
				r.SkippedBytes += len(data)
				start += int64(len(data))
				data = nil
			}
		}
		r.Lines = appendLines(r.Lines, data[:consumed], &r.SkippedBytes)
		r.Next = Cursor{Inode: p.Inode, Offset: start + int64(consumed)}
		if p.Rotated && !finished {
			// The rotated file still has unread bytes; the next call
			// continues there before reading the current file.
			break
		}
	}
	return r
}

func appendLines(lines [][]byte, data []byte, skipped *int) [][]byte {
	for len(data) > 0 {
		nl := bytes.IndexByte(data, '\n')
		line := data
		if nl >= 0 {
			line, data = data[:nl], data[nl+1:]
		} else {
			data = nil
		}
		switch {
		case len(line) > MaxQuerylogLine:
			*skipped += len(line) + 1
		case len(bytes.TrimSpace(line)) > 0:
			lines = append(lines, line)
		}
	}
	return lines
}
