package service

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"time"

	"github.com/mrRedSun/focus/internal/collector"
	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/netdata"
	"github.com/mrRedSun/focus/internal/store"
)

// DeviceStore is the persistence for devices.
type DeviceStore interface {
	ListDevices(ctx context.Context) ([]domain.Device, error)
	GetDevice(ctx context.Context, id domain.DeviceID) (domain.Device, error)
	DeviceByKey(ctx context.Context, key domain.DeviceKey) (domain.Device, error)
	UpdateDevice(ctx context.Context, id domain.DeviceID, label string, person *domain.PersonID, at time.Time) error
	SetDeviceIgnored(ctx context.Context, id domain.DeviceID, ignored bool) error
	RecogniseDevice(ctx context.Context, id domain.DeviceID, at time.Time, match store.Match) (domain.DeviceID, bool, error)
	RejectRecognition(ctx context.Context, id domain.DeviceID) error
	DeviceGroups(ctx context.Context) ([]store.DeviceGroup, error)
	ClaimDevice(ctx context.Context, c store.Claim) (domain.Device, error)
	PersonExists(ctx context.Context, id domain.PersonID) (bool, error)
	UsageTotals(ctx context.Context, r domain.MinuteRange) ([]store.UsageTotal, error)
}

// Resolver maps a client address to a device identity from the latest
// router snapshot (the collector).
type Resolver interface {
	ResolveDevice(ip netip.Addr) (domain.DeviceKey, string, bool, error)
}

// Devices lists, edits and claims devices.
type Devices struct {
	store      DeviceStore
	resolver   Resolver
	clientNets []netip.Prefix
	now        func() time.Time
	changed    func()
}

// NewDevices returns the devices service. clientNets are the LAN/VPN
// networks (networks.clients); a viewer outside them cannot be mapped to a
// device.
func NewDevices(s DeviceStore, r Resolver, clientNets []netip.Prefix, now func() time.Time) *Devices {
	return &Devices{store: s, resolver: r, clientNets: clientNets, now: now}
}

// OnChange sets a function to call after a device's owner or ignored flag
// changed (the enforcement kick: a reassigned device's blocks change).
func (d *Devices) OnChange(f func()) { d.changed = f }

func (d *Devices) notify() {
	if d.changed != nil {
		d.changed()
	}
}

// DeviceView is a device with what is known about its catalogue traffic.
type DeviceView struct {
	domain.Device
	// Recent holds one total per group with traffic in the last 24 hours;
	// only assigned devices have usage.
	Recent []store.UsageTotal
	// Touched is the last time an unassigned device used each group
	// (newest first); nothing else is stored for unassigned devices.
	Touched []store.DeviceGroup
}

// recentWindow is the "recent catalogue traffic" span on the devices page.
const recentWindow = 24 * 60

// List returns every device with its recent catalogue traffic.
func (d *Devices) List(ctx context.Context) ([]DeviceView, error) {
	devices, err := d.store.ListDevices(ctx)
	if err != nil {
		return nil, err
	}
	now := domain.MinuteOf(d.now())
	totals, err := d.store.UsageTotals(ctx, domain.MinuteRange{From: now - recentWindow, To: now + 1})
	if err != nil {
		return nil, err
	}
	touched, err := d.store.DeviceGroups(ctx)
	if err != nil {
		return nil, err
	}
	recent := map[domain.DeviceID][]store.UsageTotal{}
	for _, t := range totals {
		recent[t.Device] = append(recent[t.Device], t)
	}
	groups := map[domain.DeviceID][]store.DeviceGroup{}
	for _, g := range touched {
		groups[g.Device] = append(groups[g.Device], g)
	}
	out := make([]DeviceView, len(devices))
	for i, dev := range devices {
		out[i] = DeviceView{Device: dev, Recent: recent[dev.ID], Touched: groups[dev.ID]}
	}
	return out, nil
}

// Update sets a device's label and owner (nil unassigns it). Assigning
// starts storing usage from now; unassigning deletes the device's stored
// per-minute usage and rules out recognising it automatically.
func (d *Devices) Update(ctx context.Context, id domain.DeviceID, label string, person *domain.PersonID) (domain.Device, error) {
	clean, err := domain.ValidateDeviceLabel(label)
	if err != nil {
		return domain.Device{}, err
	}
	if err := d.checkPerson(ctx, person); err != nil {
		return domain.Device{}, err
	}
	dev, err := d.store.GetDevice(ctx, id)
	if err != nil {
		return domain.Device{}, err
	}
	if dev.Ignored && person == nil {
		return domain.Device{}, domain.Problems{"ignored": "stop ignoring the device or assign it to a person first"}.Err()
	}
	if err := d.store.UpdateDevice(ctx, id, clean, person, d.now()); err != nil {
		return domain.Device{}, err
	}
	d.notify()
	return d.store.GetDevice(ctx, id)
}

// SetIgnored marks an unassigned device ignored (everything but its
// identity is deleted and nothing more is recorded) or ends ignoring it.
func (d *Devices) SetIgnored(ctx context.Context, id domain.DeviceID, ignored bool) (domain.Device, error) {
	dev, err := d.store.GetDevice(ctx, id)
	if err != nil {
		return domain.Device{}, err
	}
	if ignored && dev.PersonID != nil {
		return domain.Device{}, domain.Problems{"ignored": "unassign the device before ignoring it"}.Err()
	}
	if err := d.store.SetDeviceIgnored(ctx, id, ignored); err != nil {
		return domain.Device{}, err
	}
	d.notify()
	return d.store.GetDevice(ctx, id)
}

// Recognise assigns an unassigned device to the owner of the assigned device
// that match names, with the same effect as a person doing it: usage counts
// from now and the owner's blocks apply. It reports that device, and false
// when match finds none.
func (d *Devices) Recognise(ctx context.Context, id domain.DeviceID, match store.Match) (domain.DeviceID, bool, error) {
	from, ok, err := d.store.RecogniseDevice(ctx, id, d.now(), match)
	if ok {
		d.notify()
	}
	return from, ok, err
}

// RejectRecognition is "not this device": it unassigns a device that was
// recognised automatically and rules out recognising it again.
func (d *Devices) RejectRecognition(ctx context.Context, id domain.DeviceID) (domain.Device, error) {
	if err := d.store.RejectRecognition(ctx, id); err != nil {
		return domain.Device{}, err
	}
	d.notify()
	return d.store.GetDevice(ctx, id)
}

// Me describes the device the dashboard is being viewed from.
type Me struct {
	User     string
	ClientIP netip.Addr
	// Pending is true before the first router snapshot, when no address
	// can be resolved yet.
	Pending bool
	// Outside is true when the address is not in the client networks: the
	// request reached focus from outside the home network (typically the
	// device does not use the home DNS), so no device can be resolved.
	Outside bool
	// Resolved is false when the router does not know the address.
	Resolved bool
	Key      domain.DeviceKey
	Hostname string
	// Device is set when the device is already known.
	Device *domain.Device
}

// WhoAmI resolves the viewer's client address to a device.
func (d *Devices) WhoAmI(ctx context.Context, user string, ip netip.Addr) (Me, error) {
	me := Me{User: user, ClientIP: ip}
	if !ip.IsValid() {
		return me, nil
	}
	if !netdata.InNets(d.clientNets, ip) {
		me.Outside = true
		return me, nil
	}
	key, host, ok, err := d.resolver.ResolveDevice(ip)
	if errors.Is(err, collector.ErrNoSnapshot) {
		me.Pending = true
		return me, nil
	}
	if err != nil || !ok {
		return me, err
	}
	me.Resolved, me.Key, me.Hostname = true, key, host
	dev, err := d.store.DeviceByKey(ctx, key)
	switch {
	case err == nil:
		me.Device = &dev
	case !errors.Is(err, domain.ErrNotFound):
		return me, err
	}
	return me, nil
}

// Claim assigns the viewer's device to a person ("this is my device").
func (d *Devices) Claim(ctx context.Context, user string, ip netip.Addr, person domain.PersonID, label string) (domain.Device, error) {
	clean, err := domain.ValidateDeviceLabel(label)
	if err != nil {
		return domain.Device{}, err
	}
	if err := d.checkPerson(ctx, &person); err != nil {
		return domain.Device{}, err
	}
	me, err := d.WhoAmI(ctx, user, ip)
	if err != nil {
		return domain.Device{}, err
	}
	if me.Outside {
		return domain.Device{}, domain.Problems{"client": "this address is outside the home network"}.Err()
	}
	if me.Pending {
		return domain.Device{}, fmt.Errorf("the router has not been read yet: %w", domain.ErrUnavailable)
	}
	if !me.Resolved {
		return domain.Device{}, domain.Problems{"client": "this address is not in the router's leases or ARP table"}.Err()
	}
	dev, err := d.store.ClaimDevice(ctx, store.Claim{
		Key: me.Key, IP: ip, Person: person, Label: clean, ClaimedBy: user, At: d.now(),
	})
	if err == nil {
		d.notify()
	}
	return dev, err
}

func (d *Devices) checkPerson(ctx context.Context, person *domain.PersonID) error {
	if person == nil {
		return nil
	}
	ok, err := d.store.PersonExists(ctx, *person)
	if err != nil {
		return err
	}
	if !ok {
		return domain.Problems{"person_id": "unknown person"}.Err()
	}
	return nil
}
