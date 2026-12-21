// Package router defines the link to the router agent and the snapshot it
// returns, and parses the agent's framed output.
package router

import (
	"context"
	"time"
)

// Cursor is the read position in AdGuard Home's query log.
type Cursor struct {
	Inode  uint64
	Offset int64
}

// QuerylogPart is one framed chunk of the query log.
type QuerylogPart struct {
	// Rotated is true for the unread tail of querylog.json.1.
	Rotated bool
	Inode   uint64
	// Size is the file size when the agent read it.
	Size   int64
	Offset int64
	Data   []byte
}

// End is the file offset just after Data.
func (p QuerylogPart) End() int64 { return p.Offset + int64(len(p.Data)) }

// Snapshot is one poll's worth of router data.
type Snapshot struct {
	Now       time.Time
	Leases    []byte
	ARP       []byte
	Conntrack []byte
	Querylog  []QuerylogPart
}

// Link fetches snapshots from the router agent.
type Link interface {
	Snapshot(ctx context.Context, cursor Cursor) (Snapshot, error)
	Close() error
}
