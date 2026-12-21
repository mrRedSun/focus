package domain

import (
	"fmt"
	"net/netip"
	"strings"
	"time"
)

// PersonID identifies a person.
type PersonID int64

// Person owns devices; their devices share each group's quota.
type Person struct {
	ID   PersonID
	Name string
}

// ValidatePersonName checks a display name.
func ValidatePersonName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > maxNameLen {
		return "", Problems{"name": fmt.Sprintf("must be 1 to %d characters", maxNameLen)}.Err()
	}
	return name, nil
}

// DeviceID identifies a device row.
type DeviceID int64

// DeviceKind says how a device is identified.
type DeviceKind string

const (
	// DeviceWiFi devices are identified by their MAC address (any LAN
	// client, wired or wireless).
	DeviceWiFi DeviceKind = "wifi"
	// DeviceWireGuard peers are identified by their fixed tunnel address.
	DeviceWireGuard DeviceKind = "wireguard"
)

// DeviceKey is the stable identity of a device: a MAC for Wi-Fi/LAN
// devices, the tunnel address for WireGuard peers.
type DeviceKey struct {
	Kind  DeviceKind
	Ident string
}

func (k DeviceKey) String() string { return string(k.Kind) + ":" + k.Ident }

// Device is a client the collector has seen or someone has claimed.
type Device struct {
	ID        DeviceID
	Key       DeviceKey
	Label     string
	Hostname  string
	PersonID  *PersonID
	LastIP    netip.Addr
	FirstSeen time.Time
	LastSeen  time.Time
	ClaimedBy string
	// Ignored devices keep only their identity; nothing is recorded about
	// them. Only unassigned devices can be ignored.
	Ignored bool
	// AssignedAt is when the device was assigned to its person; usage is
	// stored from then on (zero when unassigned or assigned before
	// assignment times were recorded).
	AssignedAt time.Time
}

// ValidateDeviceLabel checks a device label (empty is allowed).
func ValidateDeviceLabel(label string) (string, error) {
	label = strings.TrimSpace(label)
	if len(label) > maxNameLen {
		return "", Problems{"label": fmt.Sprintf("at most %d characters", maxNameLen)}.Err()
	}
	return label, nil
}
