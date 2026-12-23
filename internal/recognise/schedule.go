package recognise

import (
	"net/netip"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/presence"
)

const (
	// refreshEvery is how often a device that answered, or an assigned one,
	// is asked again.
	refreshEvery = 4 * time.Hour
	// firstRetry is the wait after an unassigned device's first silence; it
	// doubles with each further one, up to refreshEvery.
	firstRetry = 2 * time.Minute
	// addressSpacing bounds how often a changed address alone is a reason to
	// ask, for devices that hop between addresses.
	addressSpacing = 10 * time.Minute
	// recentUse is how fresh an unassigned device's last use of a group must
	// be; without one it is not asked at all.
	recentUse = presence.Window
)

// asked is the last time a device was asked for its name.
type asked struct {
	at       time.Time
	ip       netip.Addr
	assigned bool
	// silent counts the questions without an answer since the last answer.
	silent int
}

// schedule decides whom to ask for a name. It lives in memory: after a
// restart every assigned device on the network is asked once more.
type schedule map[domain.DeviceID]asked

// due reports whether to ask d now. seen is its entry in the presence
// snapshot (zero when it is not on the network).
func (s schedule) due(d domain.Device, seen presence.Sighting, now time.Time) bool {
	if d.Ignored || d.Key.Kind != domain.DeviceWiFi || !seen.Known {
		return false
	}
	assigned := d.PersonID != nil
	if !assigned && now.Sub(d.LastSeen) > recentUse {
		return false
	}
	last, known := s[d.ID]
	since := now.Sub(last.at)
	switch {
	case !known, since < 0: // never asked, or the clock went back
		return true
	case last.silent > 0 && last.assigned != assigned:
		return true
	case last.ip != seen.IP && since >= addressSpacing:
		return true
	}
	return since >= last.wait()
}

func (a asked) wait() time.Duration {
	if a.assigned || a.silent == 0 {
		return refreshEvery
	}
	wait := firstRetry
	for i := 1; i < a.silent && wait < refreshEvery; i++ {
		wait *= 2
	}
	return min(wait, refreshEvery)
}

// record notes that d was asked at ip.
func (s schedule) record(d domain.Device, ip netip.Addr, now time.Time, answered bool) {
	a := asked{at: now, ip: ip, assigned: d.PersonID != nil}
	if !answered {
		a.silent = s[d.ID].silent + 1
	}
	s[d.ID] = a
}
