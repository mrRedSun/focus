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
	SharedLookup   bool
	MarkerLookup   bool
	Active         bool
	Exempt         bool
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
	SharedLookup   bool
	MarkerLookup   bool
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
}
