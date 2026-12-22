package domain

import (
	"net/netip"
	"time"
)

// UsageMinute is the raw per-minute record for one device and group. The
// raw fields are accumulated by the collector; Active and Exempt are
// derived and rewritten by every recompute.
type UsageMinute struct {
	Device         DeviceID
	Group          GroupID
	Minute         Minute
	Bytes          int64
	AmbiguousBytes int64
	// AmbiguousAddrs is the most distinct ambiguous addresses seen in one
	// poll during the minute.
	AmbiguousAddrs int
	// SharedBytes is the part of Bytes attributed through the shared
	// address table instead of the device's own DNS answers.
	SharedBytes  int64
	SharedLookup bool
	MarkerLookup bool
	Active       bool
	Exempt       bool
}

// UsageDelta adds to a raw usage minute. The device is given by key; the
// store resolves or creates it.
type UsageDelta struct {
	Device         DeviceKey
	Group          GroupID
	Minute         Minute
	Bytes          int64
	AmbiguousBytes int64
	AmbiguousAddrs int
	// SharedBytes is the part of Bytes attributed through the shared
	// address table.
	SharedBytes  int64
	SharedLookup bool
	MarkerLookup bool
}

// DeviceSighting records that a device was seen at an address.
type DeviceSighting struct {
	Key      DeviceKey
	IP       netip.Addr
	Hostname string
	At       time.Time
}

// ChargedMinute is one minute charged to a person for a group.
type ChargedMinute struct {
	Person PersonID
	Group  GroupID
	Minute Minute
}

// WouldBeBlock is a block the policy would have started (shadow mode).
type WouldBeBlock struct {
	Person   PersonID
	Group    GroupID
	Start    Minute
	End      Minute
	UsedMin  int
	LimitMin int
	Model    QuotaModel
}

// CollectorStatus is the outcome of the latest polls.
type CollectorStatus struct {
	LastPollAt      time.Time
	LastSuccessAt   time.Time
	LastError       string
	LastDurationMS  int64
	RouterNow       time.Time
	Flows           int
	NewFlows        int
	QuerylogLines   int
	QuerylogBytes   int64
	SkippedBytes    int64
	ParseErrors     int
	UnresolvedIPs   int
	AttributionSize int
	CursorInode     uint64
	CursorOffset    int64
	// PendingFlows are unattributed flows whose bytes wait for a late DNS
	// answer (live or gone from conntrack, within the backfill window).
	PendingFlows int
	// BackfilledBytes were charged to earlier minutes after a late answer,
	// since the collector started (strong and ambiguous).
	BackfilledBytes int64
	// PendingDropped counts flows not kept because the pending table was
	// full, since the collector started.
	PendingDropped int
	// SharedSize is the number of addresses in the shared address table.
	SharedSize int
	// SharedDropped counts sightings not kept because the shared address
	// table was full, since the collector started.
	SharedDropped int
	// SharedBytes were attributed through the shared address table (strong
	// bytes, a subset of all charged bytes), since the collector started.
	SharedBytes int64
}

// SharedAddress is what the shared address table knows about one address.
// It is learned from every client's DNS answers and never records which
// device looked the address up.
type SharedAddress struct {
	Addr netip.Addr
	// OtherSeen is the last time the address answered a name outside the
	// catalogue or an exempt-marker name, for answers whose cause is not in
	// Causes (older than the causes kept, stored before causes were
	// recorded, or of an address without group sightings).
	OtherSeen time.Time
	// SharedSeen is the same for shared-class names of any group.
	SharedSeen time.Time
	// Groups are the strong-class sightings per group, by group.
	Groups []SharedSighting
	// Causes are the most recent distinct causes of the address's other and
	// shared sightings. The address's last other (shared) sighting is the
	// latest of OtherSeen (SharedSeen) and its causes of that kind.
	Causes []CollisionCause
}

// CollisionKind says which kind of sighting made an address ambiguous.
type CollisionKind string

const (
	// CollisionOther: a name outside the catalogue or an exempt-marker name.
	CollisionOther CollisionKind = "other"
	// CollisionShared: a shared-class name of any group.
	CollisionShared CollisionKind = "shared"
)

// CollisionCause is the registrable domain (eTLD+1) of a looked-up name
// that made an address ambiguous, and when the address last answered it.
type CollisionCause struct {
	Domain   string
	Kind     CollisionKind
	LastSeen time.Time
}

// GroupCollision is one cause that makes some of a group's addresses
// ambiguous in the shared address table: how many of them it collides with
// and when it was last seen. An empty Domain stands for sightings whose
// cause was not recorded.
type GroupCollision struct {
	Group     GroupID
	Domain    string
	Kind      CollisionKind
	Addresses int
	LastSeen  time.Time
}

// SharedSighting is how often and when an address answered a group's
// strong-class or co-hosted names.
type SharedSighting struct {
	Group     GroupID
	FirstSeen time.Time
	LastSeen  time.Time
	Sightings int
	// StrongSightings and StrongLastSeen count only the strong-class
	// answers among them, so an address known only through a co-hosted
	// name can be told apart (it must never be blocked).
	StrongSightings int
	StrongLastSeen  time.Time
}

// SharedChanges is what changed in the shared address table since it was
// last saved: addresses to write in full, and addresses to delete.
type SharedChanges struct {
	Upserts []SharedAddress
	Deletes []netip.Addr
}

// SharedGroupCount is how many addresses with a recent sighting for a group
// the shared address table can use (exclusive) or not (ambiguous).
type SharedGroupCount struct {
	Group     GroupID
	Exclusive int
	Ambiguous int
}
