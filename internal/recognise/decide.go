// Package recognise finds out that an unassigned Wi-Fi device is an assigned
// one that came back with a new private address: it asks devices for the
// name they announce, compares names, and assigns the device to the owner
// when nothing speaks against it. A wrong match blocks somebody else's
// device, so every doubt leaves the device unassigned.
package recognise

import (
	"net"
	"strings"

	"github.com/mrRedSun/focus/internal/domain"
)

// Network is what is known about who is on the network now.
type Network struct {
	// Settled is false while silence proves nothing (just started, or polls
	// were missed).
	Settled bool
	// Live has the devices with recent evidence of being on the network.
	Live map[domain.DeviceKey]bool
}

// Reason is why a device is or is not recognised.
type Reason string

const (
	Matched           Reason = "matched"
	NotEligible       Reason = "not an unassigned Wi-Fi device"
	RuledOut          Reason = "a person unassigned it or said it is another device"
	FixedAddress      Reason = "its address is not a private one"
	NoName            Reason = "it has not said its name"
	GenericName       Reason = "its name is not distinctive"
	NoSuchName        Reason = "no assigned device has its name"
	SeveralOwners     Reason = "devices of several people have its name"
	OtherModel        Reason = "a device with its name is another model"
	NameOfAnother     Reason = "a device with its name was said to be a different one"
	PresenceUnknown   Reason = "the network has not been watched for long enough"
	NotPresent        Reason = "it is not on the network now"
	StillPresent      Reason = "the assigned device is on the network under its own address"
	SeveralUnassigned Reason = "another unassigned device with its name is on the network"
)

// Decide says which assigned device the unassigned device id is, given
// every device and the state of the network. The device is only returned
// with Matched.
func Decide(id domain.DeviceID, devices []domain.Device, network Network) (domain.DeviceID, Reason) {
	var d domain.Device
	for _, x := range devices {
		if x.ID == id {
			d = x
		}
	}
	if r := eligible(d, network); r != Matched {
		return 0, r
	}
	var best *domain.Device
	for i := range devices {
		other := &devices[i]
		if other.ID == id || !strings.EqualFold(other.LearnedName, d.LearnedName) {
			continue
		}
		if r := contradicts(d, *other, network); r != Matched {
			return 0, r
		}
		if other.PersonID == nil {
			continue
		}
		if best != nil && *best.PersonID != *other.PersonID {
			return 0, SeveralOwners
		}
		if best == nil || closer(d, *other, *best) {
			best = other
		}
	}
	if best == nil {
		return 0, NoSuchName
	}
	return best.ID, Matched
}

// eligible checks what depends on the device alone.
func eligible(d domain.Device, network Network) Reason {
	switch {
	case d.ID == 0 || d.PersonID != nil || d.Ignored || d.Key.Kind != domain.DeviceWiFi:
		return NotEligible
	case d.AutoAssign != domain.AutoAssignAllowed:
		return RuledOut
	case !PrivateAddress(d.Key.Ident):
		return FixedAddress
	case d.LearnedName == "":
		return NoName
	case !Distinctive(d.LearnedName):
		return GenericName
	case !network.Settled:
		return PresenceUnknown
	case !network.Live[d.Key]:
		return NotPresent
	}
	return Matched
}

// contradicts checks another device with the same name for a sign that d
// is not (or may not be) the assigned one.
func contradicts(d, other domain.Device, network Network) Reason {
	live := network.Live[other.Key]
	switch {
	case other.AutoAssign == domain.AutoAssignRejected:
		return NameOfAnother
	case other.PersonID == nil && live:
		return SeveralUnassigned
	case other.PersonID == nil:
		return Matched
	case d.LearnedModel != "" && other.LearnedModel != "" && !strings.EqualFold(d.LearnedModel, other.LearnedModel):
		return OtherModel
	case live:
		return StillPresent
	}
	return Matched
}

// closer reports whether a is a better match for d than b: the same known
// model first (a laptop and a phone can share a name), then the one seen
// last.
func closer(d, a, b domain.Device) bool {
	if am, bm := a.LearnedModel == d.LearnedModel, b.LearnedModel == d.LearnedModel; am != bm {
		return am
	}
	if !a.LastSeen.Equal(b.LastSeen) {
		return a.LastSeen.After(b.LastSeen)
	}
	return a.ID > b.ID
}

// PrivateAddress reports whether a MAC is locally administered, as the
// randomised private Wi-Fi addresses are, and not burnt into the hardware.
func PrivateAddress(mac string) bool {
	hw, err := net.ParseMAC(mac)
	return err == nil && len(hw) == 6 && hw[0]&0b11 == 0b10 // local, unicast
}
