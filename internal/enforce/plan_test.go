package enforce

import (
	"net/netip"
	"slices"
	"testing"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/quota"
	"github.com/mrRedSun/focus/internal/router"
)

var (
	t0      = time.Date(2026, 12, 22, 20, 0, 0, 0, time.UTC)
	reddit  = domain.Group{ID: 1, Name: "Reddit", Mode: domain.ModeEnforce}
	youtube = domain.Group{ID: 2, Name: "YouTube", Mode: domain.ModeShadow}
	addrA   = netip.MustParseAddr("203.0.113.10")
	addrB   = netip.MustParseAddr("203.0.113.11")
	phone   = Device{ID: 1, Person: 1, Key: domain.DeviceKey{Kind: domain.DeviceWiFi, Ident: "02:00:00:00:00:01"}}
	laptop  = Device{ID: 2, Person: 1, Key: domain.DeviceKey{Kind: domain.DeviceWireGuard, Ident: "10.99.0.2"}}
	other   = Device{ID: 3, Person: 2, Key: domain.DeviceKey{Kind: domain.DeviceWiFi, Ident: "02:00:00:00:00:03"}}
)

func blocked(person domain.PersonID, group domain.GroupID, since time.Time, until time.Time) QuotaState {
	return QuotaState{Person: person, Group: group, State: quota.State{
		Blocked: true, BlockedSince: domain.MinuteOf(since), BlockedUntil: domain.MinuteOf(until),
	}}
}

func baseInput() Input {
	return Input{
		Now:       t0,
		Groups:    []domain.Group{reddit, youtube},
		States:    []QuotaState{blocked(1, 1, t0.Add(-10*time.Minute), t0.Add(8*time.Hour))},
		Devices:   []Device{laptop, phone, other},
		Addresses: map[domain.GroupID][]netip.Addr{1: {addrB, addrA}, 2: {netip.MustParseAddr("198.51.100.5")}},
		Refresh:   3 * time.Minute,
	}
}

type elem struct {
	src  string
	dest netip.Addr
	ttl  time.Duration
}

func elems(p Plan) []elem {
	out := make([]elem, len(p.Elements))
	for i, e := range p.Elements {
		src := e.MAC
		if !e.LAN() {
			src = e.Tunnel.String()
		}
		out[i] = elem{src, e.Dest, e.TTL}
	}
	return out
}

func TestBuild(t *testing.T) {
	const refresh = 3 * time.Minute
	tests := []struct {
		name   string
		edit   func(*Input)
		want   []elem
		status Status
		next   time.Time
	}{
		{
			name: "blocks every device of the person for every address",
			want: []elem{
				{"02:00:00:00:00:01", addrA, refresh}, {"02:00:00:00:00:01", addrB, refresh},
				{"10.99.0.2", addrA, refresh}, {"10.99.0.2", addrB, refresh},
			},
			status: StatusBlocking, next: t0.Add(8 * time.Hour),
		},
		{
			name: "a shadow group never blocks",
			edit: func(in *Input) { in.Groups = []domain.Group{{ID: 1, Mode: domain.ModeShadow}, youtube} },
		},
		{
			name: "a group without a mode is shadow",
			edit: func(in *Input) { in.Groups = []domain.Group{{ID: 1}} },
		},
		{
			name: "blocked in a shadow group only",
			edit: func(in *Input) { in.States = []QuotaState{blocked(1, 2, t0, t0.Add(time.Hour))} },
		},
		{
			name: "not blocked",
			edit: func(in *Input) { in.States = []QuotaState{{Person: 1, Group: 1}} },
		},
		{
			name: "the block's end is past (reset)",
			edit: func(in *Input) { in.States = []QuotaState{blocked(1, 1, t0.Add(-time.Hour), t0)} },
		},
		{
			name: "lifetime never passes the block's end",
			edit: func(in *Input) {
				in.States = []QuotaState{blocked(1, 1, t0.Add(-time.Hour), t0.Add(time.Minute))}
				in.Devices = []Device{phone}
				in.Addresses[1] = []netip.Addr{addrA}
			},
			want:   []elem{{"02:00:00:00:00:01", addrA, time.Minute}},
			status: StatusBlocking, next: t0.Add(time.Minute),
		},
		{
			name: "lifetime is capped by the agent's maximum",
			edit: func(in *Input) {
				in.Refresh = time.Hour
				in.Devices = []Device{phone}
				in.Addresses[1] = []netip.Addr{addrA}
			},
			want:   []elem{{"02:00:00:00:00:01", addrA, router.MaxTTL}},
			status: StatusBlocking, next: t0.Add(8 * time.Hour),
		},
		{
			name: "an exception lasting to the block's end lifts it",
			edit: func(in *Input) {
				in.Exceptions = []Exception{{Person: 1, Group: 1, Kind: ExceptionEarned, Start: t0.Add(-time.Minute), Until: t0.Add(8 * time.Hour)}}
			},
			status: StatusExcepted, next: t0.Add(8 * time.Hour),
		},
		{
			name: "an earned break lifts it for its minutes",
			edit: func(in *Input) {
				in.Exceptions = []Exception{{Person: 1, Group: 1, Kind: ExceptionEarned, Start: t0.Add(-time.Minute), Until: t0.Add(2 * time.Minute)}}
			},
			status: StatusExcepted, next: t0.Add(2 * time.Minute),
		},
		{
			name: "back-to-back breaks are one continuous break",
			edit: func(in *Input) {
				in.Exceptions = []Exception{
					{Person: 1, Group: 1, Kind: ExceptionEarned, Start: t0.Add(2 * time.Minute), Until: t0.Add(5 * time.Minute)},
					{Person: 1, Group: 1, Kind: ExceptionEarned, Start: t0.Add(-time.Minute), Until: t0.Add(2 * time.Minute)},
					{Person: 1, Group: 1, Kind: ExceptionEarned, Start: t0.Add(5 * time.Minute), Until: t0.Add(8 * time.Minute)},
				}
			},
			status: StatusExcepted, next: t0.Add(8 * time.Minute),
		},
		{
			name: "a queued break starts later",
			edit: func(in *Input) {
				in.Devices = []Device{phone}
				in.Addresses[1] = []netip.Addr{addrA}
				in.Exceptions = []Exception{{Person: 1, Group: 1, Kind: ExceptionEarned, Start: t0.Add(time.Minute), Until: t0.Add(4 * time.Minute)}}
			},
			want:   []elem{{"02:00:00:00:00:01", addrA, refresh}},
			status: StatusBlocking, next: t0.Add(time.Minute),
		},
		{
			name: "a shorter exception ends before the block",
			edit: func(in *Input) {
				in.Exceptions = []Exception{{Person: 1, Group: 1, Kind: ExceptionEarned, Start: t0.Add(-time.Minute), Until: t0.Add(3 * time.Minute)}}
			},
			status: StatusExcepted, next: t0.Add(3 * time.Minute),
		},
		{
			name: "an exception that ended no longer applies",
			edit: func(in *Input) {
				in.Devices = []Device{phone}
				in.Addresses[1] = []netip.Addr{addrA}
				in.Exceptions = []Exception{{Person: 1, Group: 1, Kind: ExceptionEarned, Start: t0.Add(-time.Hour), Until: t0}}
			},
			want:   []elem{{"02:00:00:00:00:01", addrA, refresh}},
			status: StatusBlocking, next: t0.Add(8 * time.Hour),
		},
		{
			name: "another person's exception does not apply",
			edit: func(in *Input) {
				in.Devices = []Device{phone}
				in.Addresses[1] = []netip.Addr{addrA}
				in.Exceptions = []Exception{{Person: 2, Group: 1, Start: t0, Until: t0.Add(time.Hour)}}
			},
			want:   []elem{{"02:00:00:00:00:01", addrA, refresh}},
			status: StatusBlocking, next: t0.Add(8 * time.Hour),
		},
		{
			name:   "no blockable addresses",
			edit:   func(in *Input) { in.Addresses = nil },
			status: StatusNoAddresses, next: t0.Add(8 * time.Hour),
		},
		{
			name: "addresses the router refuses are left out",
			edit: func(in *Input) {
				in.Devices = []Device{phone}
				in.Addresses[1] = []netip.Addr{netip.MustParseAddr("10.0.0.5"), netip.MustParseAddr("127.0.0.1"), addrA, addrA}
			},
			want:   []elem{{"02:00:00:00:00:01", addrA, refresh}},
			status: StatusBlocking, next: t0.Add(8 * time.Hour),
		},
		{
			name:   "no devices assigned",
			edit:   func(in *Input) { in.Devices = []Device{other} },
			status: StatusNoDevices, next: t0.Add(8 * time.Hour),
		},
		{
			name: "devices that cannot be matched are skipped",
			edit: func(in *Input) {
				in.Devices = []Device{
					{ID: 4, Person: 1, Key: domain.DeviceKey{Kind: domain.DeviceWiFi, Ident: "not-a-mac"}},
					{ID: 5, Person: 1, Key: domain.DeviceKey{Kind: domain.DeviceWireGuard, Ident: "203.0.113.9"}},
					{ID: 6, Person: 1, Key: domain.DeviceKey{Kind: domain.DeviceWiFi, Ident: "01:00:5e:00:00:01"}},
				}
			},
			status: StatusNoDevices, next: t0.Add(8 * time.Hour),
		},
		{
			name: "a reassigned device is no longer blocked",
			edit: func(in *Input) {
				moved := phone
				moved.Person = 2
				in.Devices = []Device{moved, laptop}
				in.Addresses[1] = []netip.Addr{addrA}
			},
			want:   []elem{{"10.99.0.2", addrA, refresh}},
			status: StatusBlocking, next: t0.Add(8 * time.Hour),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := baseInput()
			if tt.edit != nil {
				tt.edit(&in)
			}
			p := Build(in)
			got := elems(p)
			slices.SortFunc(got, func(a, b elem) int {
				if a.src != b.src {
					if a.src < b.src {
						return -1
					}
					return 1
				}
				return a.dest.Compare(b.dest)
			})
			if !slices.Equal(got, tt.want) {
				t.Errorf("elements = %+v, want %+v", got, tt.want)
			}
			if tt.status == "" {
				if len(p.Blocks) != 0 {
					t.Errorf("blocks = %+v", p.Blocks)
				}
				return
			}
			if len(p.Blocks) != 1 || p.Blocks[0].Status != tt.status {
				t.Fatalf("blocks = %+v, want status %s", p.Blocks, tt.status)
			}
			b := p.Blocks[0]
			if b.Elements != len(tt.want) || (tt.status == StatusExcepted) != (b.Exception != nil) {
				t.Errorf("block = %+v", b)
			}
			if b.Exception != nil && !b.Exception.Until.Equal(tt.next) && tt.next.Before(b.Until) {
				t.Errorf("exception until = %v, want %v", b.Exception.Until, tt.next)
			}
			if !p.NextChange.Equal(tt.next) {
				t.Errorf("next change = %v, want %v", p.NextChange, tt.next)
			}
		})
	}
}

func TestBuildRecordsTheBlock(t *testing.T) {
	p := Build(baseInput())
	b := p.Blocks[0]
	if b.Person != 1 || b.Group != 1 || b.Since != domain.MinuteOf(t0.Add(-10*time.Minute)) || !b.Until.Equal(t0.Add(8*time.Hour)) {
		t.Errorf("block = %+v", b)
	}
	if !slices.Equal(b.Addresses, []netip.Addr{addrA, addrB}) || !slices.Equal(b.Devices, []domain.DeviceID{1, 2}) {
		t.Errorf("addresses %v devices %v", b.Addresses, b.Devices)
	}
}

func TestBuildHonoursTheRouterLimit(t *testing.T) {
	in := baseInput()
	in.Devices = nil
	for i := range 20 {
		in.Devices = append(in.Devices, Device{ID: domain.DeviceID(i + 1), Person: 1, Key: domain.DeviceKey{
			Kind: domain.DeviceWireGuard, Ident: netip.AddrFrom4([4]byte{10, 99, 0, byte(i + 2)}).String(),
		}})
	}
	in.Addresses[1] = nil
	for i := range MaxAddressesPerGroup + 10 {
		in.Addresses[1] = append(in.Addresses[1], netip.AddrFrom4([4]byte{203, 0, byte(i >> 8), byte(i)}))
	}
	p := Build(in)
	if len(p.Elements) != router.MaxElements {
		t.Fatalf("elements = %d", len(p.Elements))
	}
	if want := 20*MaxAddressesPerGroup - router.MaxElements; p.Dropped != want {
		t.Errorf("dropped = %d, want %d", p.Dropped, want)
	}
	if _, err := router.EncodeApply(p.Elements); err != nil {
		t.Errorf("the router would refuse the plan: %v", err)
	}
}

func TestBuildIsDeterministic(t *testing.T) {
	a, b := Build(baseInput()), Build(baseInput())
	ea, _ := router.EncodeApply(a.Elements)
	eb, _ := router.EncodeApply(b.Elements)
	if string(ea) != string(eb) {
		t.Fatal("same input, different plans")
	}
}
