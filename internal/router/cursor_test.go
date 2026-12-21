package router

import (
	"strings"
	"testing"
)

func lines(r QuerylogRead) string {
	out := make([]string, len(r.Lines))
	for i, l := range r.Lines {
		out[i] = string(l)
	}
	return strings.Join(out, "|")
}

func TestQuerylogLines(t *testing.T) {
	tests := []struct {
		name        string
		parts       []QuerylogPart
		aligned     Cursor
		wantLines   string
		wantNext    Cursor
		wantSkipped int
	}{
		{
			name:      "complete lines from the aligned cursor",
			parts:     []QuerylogPart{{Inode: 5, Size: 100, Offset: 10, Data: []byte("a\nb\n")}},
			aligned:   Cursor{Inode: 5, Offset: 10},
			wantLines: "a|b",
			wantNext:  Cursor{Inode: 5, Offset: 14},
		},
		{
			name:      "trailing partial line waits for the next call",
			parts:     []QuerylogPart{{Inode: 5, Size: 100, Offset: 0, Data: []byte("a\nb")}},
			wantLines: "a",
			wantNext:  Cursor{Inode: 5, Offset: 2},
		},
		{
			name:        "unaligned start drops the first partial line",
			parts:       []QuerylogPart{{Inode: 5, Size: 100, Offset: 40, Data: []byte("tail\nc\nd\n")}},
			aligned:     Cursor{Inode: 5, Offset: 10},
			wantLines:   "c|d",
			wantNext:    Cursor{Inode: 5, Offset: 49},
			wantSkipped: 5,
		},
		{
			name: "rotated tail then current file",
			parts: []QuerylogPart{
				{Rotated: true, Inode: 4, Size: 20, Offset: 14, Data: []byte("x\nlast")},
				{Inode: 5, Size: 4, Offset: 0, Data: []byte("n1\nn")},
			},
			aligned:   Cursor{Inode: 4, Offset: 14},
			wantLines: "x|last|n1",
			wantNext:  Cursor{Inode: 5, Offset: 3},
		},
		{
			name: "capped rotated part keeps the cursor in the old file",
			parts: []QuerylogPart{
				{Rotated: true, Inode: 4, Size: 1000, Offset: 0, Data: []byte("r1\nr2\nr3")},
				{Inode: 5, Size: 50, Offset: 0, Data: nil},
			},
			wantLines: "r1|r2",
			wantNext:  Cursor{Inode: 4, Offset: 6},
		},
		{
			name:      "blank lines are ignored",
			parts:     []QuerylogPart{{Inode: 5, Size: 9, Offset: 0, Data: []byte("a\n\n  \nb\n")}},
			wantLines: "a|b",
			wantNext:  Cursor{Inode: 5, Offset: 8},
		},
		{
			name:     "missing query log",
			parts:    []QuerylogPart{{}},
			wantNext: Cursor{},
		},
		{
			name:        "over-long chunk without newline is skipped",
			parts:       []QuerylogPart{{Inode: 5, Size: MaxQuerylogLine + 10, Offset: 0, Data: make([]byte, MaxQuerylogLine)}},
			wantNext:    Cursor{Inode: 5, Offset: MaxQuerylogLine},
			wantSkipped: MaxQuerylogLine,
		},
		{
			name:        "over-long complete line is skipped",
			parts:       []QuerylogPart{{Inode: 5, Size: 1 << 22, Offset: 0, Data: []byte(strings.Repeat("x", MaxQuerylogLine+1) + "\nok\n")}},
			wantLines:   "ok",
			wantNext:    Cursor{Inode: 5, Offset: MaxQuerylogLine + 5},
			wantSkipped: MaxQuerylogLine + 2,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := Snapshot{Querylog: tt.parts}.QuerylogLines(tt.aligned)
			if got := lines(r); got != tt.wantLines {
				t.Errorf("lines = %q, want %q", got, tt.wantLines)
			}
			if r.Next != tt.wantNext {
				t.Errorf("next = %+v, want %+v", r.Next, tt.wantNext)
			}
			if r.SkippedBytes != tt.wantSkipped {
				t.Errorf("skipped = %d, want %d", r.SkippedBytes, tt.wantSkipped)
			}
		})
	}
}
