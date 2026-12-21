package service

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"time"

	"github.com/mrRedSun/focus/internal/collector"
	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/store"
)

// DeviceStore is the persistence for devices.
type DeviceStore interface {
	ListDevices(ctx context.Context) ([]domain.Device, error)
	GetDevice(ctx context.Context, id domain.DeviceID) (domain.Device, error)
	DeviceByKey(ctx context.Context, key domain.DeviceKey) (domain.Device, error)
	UpdateDevice(ctx context.Context, id domain.DeviceID, label string, person *domain.PersonID) error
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
	store    DeviceStore
	resolver Resolver
	now      func() time.Time
}

// NewDevices returns the devices service.
func NewDevices(s DeviceStore, r Resolver, now func() time.Time) *Devices {
	return &Devices{store: s, resolver: r, now: now}
}

// DeviceView is a device with its catalogue traffic over the last day.
type DeviceView struct {
	domain.Device
	// Recent holds one total per group with traffic in the last 24 hours.
	Recent []store.UsageTotal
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
	byDevice := map[domain.DeviceID][]store.UsageTotal{}
	for _, t := range totals {
		byDevice[t.Device] = append(byDevice[t.Device], t)
	}
	out := make([]DeviceView, len(devices))
	for i, dev := range devices {
		out[i] = DeviceView{Device: dev, Recent: byDevice[dev.ID]}
	}
	return out, nil
}

// Update sets a device's label and owner (nil unassigns it).
func (d *Devices) Update(ctx context.Context, id domain.DeviceID, label string, person *domain.PersonID) (domain.Device, error) {
	clean, err := domain.ValidateDeviceLabel(label)
	if err != nil {
		return domain.Device{}, err
	}
	if err := d.checkPerson(ctx, person); err != nil {
		return domain.Device{}, err
	}
	if err := d.store.UpdateDevice(ctx, id, clean, person); err != nil {
		return domain.Device{}, err
	}
	return d.store.GetDevice(ctx, id)
}

// Me describes the device the dashboard is being viewed from.
type Me struct {
	User     string
	ClientIP netip.Addr
	// Pending is true before the first router snapshot, when no address
	// can be resolved yet.
	Pending bool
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
	if me.Pending {
		return domain.Device{}, fmt.Errorf("the router has not been read yet: %w", domain.ErrUnavailable)
	}
	if !me.Resolved {
		return domain.Device{}, domain.Problems{"client": "this address is not in the router's leases or ARP table"}.Err()
	}
	return d.store.ClaimDevice(ctx, store.Claim{
		Key: me.Key, IP: ip, Person: person, Label: clean, ClaimedBy: user, At: d.now(),
	})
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
