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
	// sharedBytes is the part of bytes attributed through the shared table.
	sharedBytes    int64
	ambiguousAddrs int
	shared, marker bool
}

// pollState is the work of one poll, before devices are resolved.
type pollState struct {
	cat         *catalogue.Catalogue
	settings    Settings
	neighbors   netdata.Neighbors
	buckets     map[bucket]*bucketData
	ambiguous   map[bucket]map[netip.Addr]bool
	unresolved  map[netip.Addr]bool
	parseErrors int
	// backfilled is the bytes charged this poll from pending flows.
	backfilled int64
	// sharedBytes is the strong bytes attributed this poll through the
	// shared address table.
	sharedBytes int64
}

func newPollState(groups []domain.Group, s Settings, n netdata.Neighbors) *pollState {
	return &pollState{
		cat: catalogue.New(groups), settings: s, neighbors: n,
		buckets: map[bucket]*bucketData{}, ambiguous: map[bucket]map[netip.Addr]bool{},
		unresolved: map[netip.Addr]bool{},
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

// ingestQuerylog feeds answers to the per-client attribution table and the
// shared address table, and records shared and exempt-marker lookups as
// presence signals. Answers AdGuard filtered are not address facts, so the
// shared table skips them.
func (p *pollState) ingestQuerylog(lines [][]byte, attr *attribution.Tracker, shared *attribution.SharedTable) {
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
		// The cause of a collision is the registrable domain of the name the
		// client asked for (webview.devvit.net → devvit.net). Strong and
		// co-hosted answers are sightings, not collisions.
		var cause string
		if (!matched || !m.Class.Sighting()) && len(e.Chain) > 0 && len(e.Addresses) > 0 {
			cause = catalogue.Registrable(e.Chain[0])
		}
		attr.Observe(e.Client, e.Time, match, cause, e.Addresses)
		if !e.Filtered {
			shared.Observe(e.Time, match, cause, e.Addresses)
		}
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
// flow targets, spread over the minutes since the previous poll. Flows to
// local destinations (the router's DNS, LAN-to-LAN) are dropped before the
// flow tracker, so they cost nothing and do not count as new flows.
//
// A flow keeps its first classification for its lifetime (see
// attribution.Stick), so bytes of a connection that outlives its DNS entry
// still count. The classification is stored as the flow's label in the
// flow tracker and disappears with the flow.
//
// The bytes of a flow that is still Unknown wait in pending for up to the
// backfill window. When a late query-log answer attributes the flow (live or
// already gone from conntrack), they are charged to their original minutes.
//
// shared is the fallback for flows the device's own answers leave Unknown;
// nil turns the fallback off.
func (p *pollState) ingestFlows(all []netdata.Flow, now time.Time, ft *flows.Tracker[attribution.Result], attr *attribution.Tracker, shared *attribution.SharedTable, pending *pendingFlows) flows.Update[attribution.Result] {
	current := make([]netdata.Flow, 0, len(all))
	for _, f := range all {
		if netdata.InNets(p.settings.ClientNets, f.Key.Src) && !netdata.InNets(p.settings.LocalNets, f.Key.Dst) {
			current = append(current, f)
		}
	}
	u := ft.Update(current, now)
	pending.expire(now)
	touched := make(map[netdata.FlowKey]bool, len(u.Deltas))
	for _, d := range u.Deltas {
		touched[d.Key] = true
		at := now
		if f, ok := pending.flows[d.Key]; ok {
			at = f.firstSeen
		}
		res := classify(d.Label, d.Key, at, attr, shared)
		shares := flows.Spread(d.Bytes, u.Since, now)
		if res.Status == attribution.Unknown {
			pending.add(d.Key, now, shares)
			continue
		}
		ft.SetLabel(d.Key, res)
		if f := pending.take(d.Key); f != nil {
			p.backfilled += p.charge(d.Key, res, f.minutes)
		}
		p.charge(d.Key, res, shares)
	}
	// Flows without new bytes this poll, or gone from conntrack, may have
	// been attributed by answers that arrived late.
	for k, f := range pending.flows {
		if touched[k] {
			continue
		}
		res := classify(attribution.Result{}, k, f.firstSeen, attr, shared)
		if res.Status == attribution.Unknown {
			continue
		}
		ft.SetLabel(k, res) // ignored when the flow is gone
		pending.take(k)
		p.backfilled += p.charge(k, res, f.minutes)
	}
	for k, addrs := range p.ambiguous {
		p.at(k.ip, k.group, k.minute).ambiguousAddrs = len(addrs)
	}
	return u
}

// classify merges a flow's remembered classification with a lookup at at:
// the device's own answers first, then the shared table when they leave the
// flow Unknown (see attribution.Stick for which result wins). An Excluded
// result (the device resolved the address for a co-hosted name) never falls
// back to the shared table, and charge counts nothing for it.
func classify(memo attribution.Result, key netdata.FlowKey, at time.Time, attr *attribution.Tracker, shared *attribution.SharedTable) attribution.Result {
	now := attr.Lookup(key.Src, key.Dst, at)
	if now.Status == attribution.Unknown && shared != nil {
		now = shared.Lookup(key.Dst, at)
	}
	return attribution.Stick(memo, now)
}

// charge adds a flow's bytes per minute to its group(s) and returns the
// bytes charged.
func (p *pollState) charge(key netdata.FlowKey, res attribution.Result, shares []flows.MinuteBytes) int64 {
	var total int64
	for _, share := range shares {
		total += int64(share.Bytes)
		switch res.Status {
		case attribution.Strong:
			b := p.at(key.Src, res.Groups[0], share.Minute)
			b.bytes += int64(share.Bytes)
			if res.Source == attribution.SourceShared {
				b.sharedBytes += int64(share.Bytes)
				p.sharedBytes += int64(share.Bytes)
			}
		case attribution.Ambiguous:
			for _, g := range res.Groups {
				p.at(key.Src, g, share.Minute).ambiguousBytes += int64(share.Bytes)
				k := bucket{ip: key.Src, group: g, minute: share.Minute}
				if p.ambiguous[k] == nil {
					p.ambiguous[k] = map[netip.Addr]bool{}
				}
				p.ambiguous[k][key.Dst] = true
			}
		}
	}
	return total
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

// wifiDevice is resolveDevice for LAN devices in the client networks only.
func wifiDevice(ip netip.Addr, s Settings, neighbors netdata.Neighbors) (domain.DeviceKey, bool) {
	if !netdata.InNets(s.ClientNets, ip) {
		return domain.DeviceKey{}, false
	}
	key, _, ok := resolveDevice(ip, s.WireGuardNets, neighbors)
	return key, ok && key.Kind == domain.DeviceWiFi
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
			Bytes: b.bytes, AmbiguousBytes: b.ambiguousBytes, AmbiguousAddrs: b.ambiguousAddrs, SharedBytes: b.sharedBytes,
			SharedLookup: b.shared, MarkerLookup: b.marker,
		})
	}
	return sightings, usage
}
