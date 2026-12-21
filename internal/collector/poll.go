package collector

import (
	"errors"
	"net/netip"
	"time"

	"github.com/mrRedSun/focus/internal/attribution"
	"github.com/mrRedSun/focus/internal/catalogue"
	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/flows"
	"github.com/mrRedSun/focus/internal/netdata"
	"github.com/mrRedSun/focus/internal/querylog"
)

// bucket accumulates one poll's data for a client, group and minute.
type bucket struct {
	ip     netip.Addr
	group  domain.GroupID
	minute domain.Minute
}

type bucketData struct {
	bytes, ambiguousBytes int64
	ambiguousAddrs        int
	shared, marker        bool
}

// pollState is the work of one poll, before devices are resolved.
type pollState struct {
	cat         *catalogue.Catalogue
	settings    Settings
	neighbors   netdata.Neighbors
	buckets     map[bucket]*bucketData
	unresolved  map[netip.Addr]bool
	parseErrors int
}

func newPollState(groups []domain.Group, s Settings, n netdata.Neighbors) *pollState {
	return &pollState{
		cat: catalogue.New(groups), settings: s, neighbors: n,
		buckets: map[bucket]*bucketData{}, unresolved: map[netip.Addr]bool{},
	}
}

func (p *pollState) at(ip netip.Addr, g domain.GroupID, m domain.Minute) *bucketData {
	k := bucket{ip: ip, group: g, minute: m}
	b, ok := p.buckets[k]
	if !ok {
		b = &bucketData{}
		p.buckets[k] = b
	}
	return b
}

// ingestQuerylog feeds answers to the attribution table and records
// shared and exempt-marker lookups as presence signals.
func (p *pollState) ingestQuerylog(lines [][]byte, attr *attribution.Tracker) {
	for _, line := range lines {
		e, err := querylog.Parse(line)
		if errors.Is(err, querylog.ErrSkip) {
			continue
		}
		if err != nil {
			p.parseErrors++
			continue
		}
		if !netdata.InNets(p.settings.ClientNets, e.Client) {
			continue
		}
		m, matched := p.cat.MatchChain(e.Chain)
		var match *catalogue.Match
		if matched {
			match = &m
		}
		attr.Observe(e.Client, e.Time, match, e.Addresses)
		if !matched {
			continue
		}
		switch m.Class {
		case domain.ClassShared:
			p.at(e.Client, m.Group, domain.MinuteOf(e.Time)).shared = true
		case domain.ClassExemptMarker:
			p.at(e.Client, m.Group, domain.MinuteOf(e.Time)).marker = true
		}
	}
}

// ingestFlows charges download deltas to the group of the address each
// flow targets, spread over the minutes since the previous poll.
//
// A flow keeps its first classification for its lifetime (see
// attribution.Stick), so bytes of a connection that outlives its DNS entry
// still count. The classification is stored as the flow's label in the
// flow tracker and disappears with the flow.
func (p *pollState) ingestFlows(all []netdata.Flow, now time.Time, ft *flows.Tracker[attribution.Result], attr *attribution.Tracker) flows.Update[attribution.Result] {
	current := make([]netdata.Flow, 0, len(all))
	for _, f := range all {
		if netdata.InNets(p.settings.ClientNets, f.Key.Src) {
			current = append(current, f)
		}
	}
	u := ft.Update(current, now)
	ambiguous := map[bucket]map[netip.Addr]bool{}
	for _, d := range u.Deltas {
		res := attribution.Stick(d.Label, attr.Lookup(d.Key.Src, d.Key.Dst, now))
		if res.Status != attribution.Unknown {
			ft.SetLabel(d.Key, res)
		}
		switch res.Status {
		case attribution.Strong:
			for _, share := range flows.Spread(d.Bytes, u.Since, now) {
				p.at(d.Key.Src, res.Groups[0], share.Minute).bytes += int64(share.Bytes)
			}
		case attribution.Ambiguous:
			for _, g := range res.Groups {
				for _, share := range flows.Spread(d.Bytes, u.Since, now) {
					p.at(d.Key.Src, g, share.Minute).ambiguousBytes += int64(share.Bytes)
					k := bucket{ip: d.Key.Src, group: g, minute: share.Minute}
					if ambiguous[k] == nil {
						ambiguous[k] = map[netip.Addr]bool{}
					}
					ambiguous[k][d.Key.Dst] = true
				}
			}
		}
	}
	for k, addrs := range ambiguous {
		p.at(k.ip, k.group, k.minute).ambiguousAddrs = len(addrs)
	}
	return u
}

// resolveDevice maps a client address to a device identity: WireGuard
// peers by tunnel address, everything else by the MAC from leases or ARP.
func resolveDevice(ip netip.Addr, wireGuard []netip.Prefix, neighbors netdata.Neighbors) (domain.DeviceKey, string, bool) {
	if netdata.InNets(wireGuard, ip) {
		return domain.DeviceKey{Kind: domain.DeviceWireGuard, Ident: ip.String()}, "", true
	}
	n, ok := neighbors[ip]
	if !ok {
		return domain.DeviceKey{}, "", false
	}
	return domain.DeviceKey{Kind: domain.DeviceWiFi, Ident: n.MAC}, n.Hostname, true
}

// result resolves devices and returns the sightings and usage deltas.
// Clients that cannot be resolved are counted as unresolved and dropped.
func (p *pollState) result(now time.Time) ([]domain.DeviceSighting, []domain.UsageDelta) {
	seen := map[domain.DeviceKey]bool{}
	var sightings []domain.DeviceSighting
	var usage []domain.UsageDelta
	for k, b := range p.buckets {
		key, host, ok := resolveDevice(k.ip, p.settings.WireGuardNets, p.neighbors)
		if !ok {
			p.unresolved[k.ip] = true
			continue
		}
		if !seen[key] {
			seen[key] = true
			sightings = append(sightings, domain.DeviceSighting{Key: key, IP: k.ip, Hostname: host, At: now})
		}
		usage = append(usage, domain.UsageDelta{
			Device: key, Group: k.group, Minute: k.minute,
			Bytes: b.bytes, AmbiguousBytes: b.ambiguousBytes, AmbiguousAddrs: b.ambiguousAddrs,
			SharedLookup: b.shared, MarkerLookup: b.marker,
		})
	}
	return sightings, usage
}
