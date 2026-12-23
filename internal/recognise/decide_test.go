package recognise

import (
	"fmt"
	"testing"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
)

var t0 = time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC)

func mac(n int) domain.DeviceKey {
	return domain.DeviceKey{Kind: domain.DeviceWiFi, Ident: fmt.Sprintf("02:00:00:00:00:%02x", n)}
}

func owner(id domain.PersonID) *domain.PersonID { return &id }

// scene is device 1, assigned and gone, and device 2, unassigned and on the
// network with the same name.
type scene struct {
	devices []domain.Device
	network Network
}

func newScene() *scene {
	return &scene{
		devices: []domain.Device{
			{ID: 1, Key: mac(1), PersonID: owner(1), LearnedName: "Zephyr", LearnedModel: "ExampleBook1,2", LastSeen: t0, AutoAssign: domain.AutoAssignAllowed},
			{ID: 2, Key: mac(2), LearnedName: "zephyr", LearnedModel: "ExampleBook1,2", LastSeen: t0, AutoAssign: domain.AutoAssignAllowed},
		},
		network: Network{Settled: true, Live: map[domain.DeviceKey]bool{mac(2): true}},
	}
}

func (s *scene) add(d domain.Device) {
	d.ID = domain.DeviceID(len(s.devices) + 1)
	d.Key = mac(int(d.ID))
	if d.AutoAssign == "" {
		d.AutoAssign = domain.AutoAssignAllowed
	}
	s.devices = append(s.devices, d)
}

func TestDecide(t *testing.T) {
	tests := []struct {
		name string
		edit func(s *scene, assigned, d *domain.Device)
		want Reason
		from domain.DeviceID
	}{
		{"same name, old address gone", func(*scene, *domain.Device, *domain.Device) {}, Matched, 1},
		{"model unknown on the device", func(_ *scene, _, d *domain.Device) { d.LearnedModel = "" }, Matched, 1},
		{"model unknown on the assigned one", func(_ *scene, a, _ *domain.Device) { a.LearnedModel = "" }, Matched, 1},
		{"assigned one has a hardware address", func(_ *scene, a, _ *domain.Device) { a.Key.Ident = "00:00:5e:00:53:01" }, Matched, 1},
		{"several old addresses: the last seen", func(s *scene, _, _ *domain.Device) {
			s.add(domain.Device{PersonID: owner(1), LearnedName: "Zephyr", LearnedModel: "ExampleBook1,2", LastSeen: t0.Add(time.Hour)})
		}, Matched, 3},
		{"a phone shares the name: the same model wins", func(s *scene, _, _ *domain.Device) {
			s.add(domain.Device{PersonID: owner(1), LearnedName: "Zephyr", LastSeen: t0.Add(time.Hour)})
		}, Matched, 1},
		{"an unassigned namesake that is gone", func(s *scene, _, _ *domain.Device) {
			s.add(domain.Device{LearnedName: "Zephyr"})
		}, Matched, 1},

		{"already assigned", func(_ *scene, _, d *domain.Device) { d.PersonID = owner(1) }, NotEligible, 0},
		{"ignored", func(_ *scene, _, d *domain.Device) { d.Ignored = true }, NotEligible, 0},
		{"WireGuard peer", func(_ *scene, _, d *domain.Device) { d.Key.Kind = domain.DeviceWireGuard }, NotEligible, 0},
		{"unassigned by a person", func(_ *scene, _, d *domain.Device) { d.AutoAssign = domain.AutoAssignNever }, RuledOut, 0},
		{"not this device", func(_ *scene, _, d *domain.Device) { d.AutoAssign = domain.AutoAssignRejected }, RuledOut, 0},
		{"hardware address", func(s *scene, _, d *domain.Device) {
			d.Key.Ident = "00:00:5e:00:53:02"
			s.network.Live[d.Key] = true
		}, FixedAddress, 0},
		{"no name", func(_ *scene, a, d *domain.Device) { a.LearnedName, d.LearnedName = "", "" }, NoName, 0},
		{"generic name", func(_ *scene, a, d *domain.Device) { a.LearnedName, d.LearnedName = "MacBook-Pro", "MacBook-Pro" }, GenericName, 0},
		{"another name", func(_ *scene, _, d *domain.Device) { d.LearnedName = "Zephyr-2" }, NoSuchName, 0},
		{"the namesake is unassigned", func(_ *scene, a, _ *domain.Device) { a.PersonID = nil }, NoSuchName, 0},
		{"two owners", func(s *scene, _, _ *domain.Device) {
			s.add(domain.Device{PersonID: owner(2), LearnedName: "ZEPHYR"})
		}, SeveralOwners, 0},
		{"another model", func(_ *scene, _, d *domain.Device) { d.LearnedModel = "ExampleBook9,9" }, OtherModel, 0},
		{"one of several is another model", func(s *scene, _, _ *domain.Device) {
			s.add(domain.Device{PersonID: owner(1), LearnedName: "Zephyr", LearnedModel: "ExampleBook9,9"})
		}, OtherModel, 0},
		{"the assigned one is on the network", func(s *scene, a, _ *domain.Device) { s.network.Live[a.Key] = true }, StillPresent, 0},
		{"one of several assigned is on the network", func(s *scene, _, _ *domain.Device) {
			s.add(domain.Device{PersonID: owner(1), LearnedName: "Zephyr"})
			s.network.Live[mac(3)] = true
		}, StillPresent, 0},
		{"presence not settled", func(s *scene, _, _ *domain.Device) { s.network.Settled = false }, PresenceUnknown, 0},
		{"the device itself left", func(s *scene, _, d *domain.Device) { delete(s.network.Live, d.Key) }, NotPresent, 0},
		{"two candidates on the network", func(s *scene, _, _ *domain.Device) {
			s.add(domain.Device{LearnedName: "Zephyr"})
			s.network.Live[mac(3)] = true
		}, SeveralUnassigned, 0},
		{"the name was rejected on another address", func(s *scene, _, _ *domain.Device) {
			s.add(domain.Device{LearnedName: "Zephyr", AutoAssign: domain.AutoAssignRejected})
		}, NameOfAnother, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newScene()
			tt.edit(s, &s.devices[0], &s.devices[1])
			if from, reason := Decide(2, s.devices, s.network); from != tt.from || reason != tt.want {
				t.Fatalf("got %d, %q; want %d, %q", from, reason, tt.from, tt.want)
			}
		})
	}
	if _, reason := Decide(99, newScene().devices, newScene().network); reason != NotEligible {
		t.Fatalf("missing device: %q", reason)
	}
}
