package flows

import (
	"net/netip"
	"testing"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/netdata"
)

var (
	t0 = time.Date(2026, 12, 21, 8, 0, 30, 0, time.UTC)
	k1 = netdata.FlowKey{Proto: "tcp", Src: netip.MustParseAddr("10.20.0.20"), Dst: netip.MustParseAddr("198.51.100.1"), SPort: 5000, DPort: 443}
	k2 = netdata.FlowKey{Proto: "udp", Src: netip.MustParseAddr("10.20.0.20"), Dst: netip.MustParseAddr("198.51.100.2"), SPort: 5001, DPort: 443}
)

func flow(k netdata.FlowKey, b uint64) netdata.Flow { return netdata.Flow{Key: k, ReplyBytes: b} }

func TestUpdate(t *testing.T) {
	tr := New[string](3 * time.Minute)

	u := tr.Update([]netdata.Flow{flow(k1, 1000)}, t0)
	if !u.Baseline || len(u.Deltas) != 0 {
		t.Fatalf("first poll must be a baseline: %+v", u)
	}

	u = tr.Update([]netdata.Flow{flow(k1, 5000), flow(k2, 700)}, t0.Add(time.Minute))
	if u.Baseline || !u.Since.Equal(t0) || u.Flows != 2 || u.NewFlows != 1 {
		t.Fatalf("second poll: %+v", u)
	}
	want := map[netdata.FlowKey]Delta[string]{
		k1: {Key: k1, Bytes: 4000},
		k2: {Key: k2, Bytes: 700, New: true}, // a new flow is charged in full
	}
	assertDeltas(t, u.Deltas, want)

	// Unchanged counters give no delta; a counter that went backwards is a
	// reused tuple, so the flow is new and its whole count is charged.
	u = tr.Update([]netdata.Flow{flow(k1, 5000), flow(k2, 100)}, t0.Add(2*time.Minute))
	assertDeltas(t, u.Deltas, map[netdata.FlowKey]Delta[string]{k2: {Key: k2, Bytes: 100, New: true}})

	// A flow that disappeared and returns is new again.
	tr.Update([]netdata.Flow{flow(k2, 100)}, t0.Add(3*time.Minute))
	u = tr.Update([]netdata.Flow{flow(k1, 9000), flow(k2, 100)}, t0.Add(4*time.Minute))
	assertDeltas(t, u.Deltas, map[netdata.FlowKey]Delta[string]{k1: {Key: k1, Bytes: 9000, New: true}})
}

func TestUpdateRestartsBaselineAfterLongGap(t *testing.T) {
	tr := New[string](3 * time.Minute)
	tr.Update([]netdata.Flow{flow(k1, 1000)}, t0)
	u := tr.Update([]netdata.Flow{flow(k1, 9_000_000)}, t0.Add(10*time.Minute))
	if !u.Baseline || len(u.Deltas) != 0 {
		t.Fatalf("long gap must not charge: %+v", u)
	}
	u = tr.Update([]netdata.Flow{flow(k1, 9_001_000)}, t0.Add(11*time.Minute))
	assertDeltas(t, u.Deltas, map[netdata.FlowKey]Delta[string]{k1: {Key: k1, Bytes: 1000}})
}

func TestUpdateClockGoingBackwardsIsABaseline(t *testing.T) {
	tr := New[string](3 * time.Minute)
	tr.Update([]netdata.Flow{flow(k1, 1000)}, t0)
	if u := tr.Update([]netdata.Flow{flow(k1, 2000)}, t0.Add(-time.Minute)); !u.Baseline {
		t.Fatalf("want baseline: %+v", u)
	}
}

func assertDeltas(t *testing.T, got []Delta[string], want map[netdata.FlowKey]Delta[string]) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("deltas = %+v, want %+v", got, want)
	}
	for _, d := range got {
		if want[d.Key] != d {
			t.Errorf("delta %+v, want %+v", d, want[d.Key])
		}
	}
}

func TestLabelsFollowTheFlow(t *testing.T) {
	tr := New[string](3 * time.Minute)
	tr.Update([]netdata.Flow{flow(k1, 0), flow(k2, 0)}, t0)
	tr.SetLabel(k1, "reddit")
	tr.SetLabel(netdata.FlowKey{Proto: "tcp"}, "ignored") // not a live flow

	// The label comes back with the flow's next delta.
	u := tr.Update([]netdata.Flow{flow(k1, 100), flow(k2, 50)}, t0.Add(time.Minute))
	assertDeltas(t, u.Deltas, map[netdata.FlowKey]Delta[string]{
		k1: {Key: k1, Bytes: 100, Label: "reddit"},
		k2: {Key: k2, Bytes: 50},
	})

	// A poll without bytes and a baseline after a long gap keep it.
	tr.Update([]netdata.Flow{flow(k1, 100)}, t0.Add(2*time.Minute))
	tr.Update([]netdata.Flow{flow(k1, 200)}, t0.Add(20*time.Minute))
	u = tr.Update([]netdata.Flow{flow(k1, 300)}, t0.Add(21*time.Minute))
	assertDeltas(t, u.Deltas, map[netdata.FlowKey]Delta[string]{k1: {Key: k1, Bytes: 100, Label: "reddit"}})

	// Tuple reuse (counter backwards) drops it.
	u = tr.Update([]netdata.Flow{flow(k1, 10)}, t0.Add(22*time.Minute))
	assertDeltas(t, u.Deltas, map[netdata.FlowKey]Delta[string]{k1: {Key: k1, Bytes: 10, New: true}})

	// A flow that disappears loses its state; the tracker holds only live flows.
	tr.SetLabel(k1, "youtube")
	tr.Update([]netdata.Flow{flow(k2, 1)}, t0.Add(23*time.Minute))
	u = tr.Update([]netdata.Flow{flow(k1, 20), flow(k2, 1)}, t0.Add(24*time.Minute))
	assertDeltas(t, u.Deltas, map[netdata.FlowKey]Delta[string]{k1: {Key: k1, Bytes: 20, New: true}})
	if tr.Len() != 2 {
		t.Fatalf("tracked flows = %d", tr.Len())
	}
}

func TestSpread(t *testing.T) {
	at := func(h, m, s int) time.Time { return time.Date(2026, 12, 21, h, m, s, 0, time.UTC) }
	min := func(h, m int) domain.Minute { return domain.MinuteOf(at(h, m, 0)) }
	tests := []struct {
		name     string
		bytes    uint64
		from, to time.Time
		want     []MinuteBytes
	}{
		{"within one minute", 600, at(8, 0, 10), at(8, 0, 50), []MinuteBytes{{min(8, 0), 600}}},
		{"across a minute boundary", 600, at(8, 0, 30), at(8, 1, 30), []MinuteBytes{{min(8, 0), 300}, {min(8, 1), 300}}},
		{"two-minute poll fills both minutes", 1200, at(8, 0, 0), at(8, 2, 0), []MinuteBytes{{min(8, 0), 600}, {min(8, 1), 600}}},
		{"rounding rest goes to the last minute", 10, at(8, 0, 0), at(8, 3, 0), []MinuteBytes{{min(8, 0), 3}, {min(8, 1), 3}, {min(8, 2), 4}}},
		{"empty interval charges the end minute", 5, at(8, 0, 30), at(8, 0, 30), []MinuteBytes{{min(8, 0), 5}}},
		{"zero bytes", 0, at(8, 0, 0), at(8, 1, 0), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Spread(tt.bytes, tt.from, tt.to)
			if len(got) != len(tt.want) {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
			var sum uint64
			for i := range got {
				sum += got[i].Bytes
				if got[i] != tt.want[i] {
					t.Errorf("share %d = %+v, want %+v", i, got[i], tt.want[i])
				}
			}
			if sum != tt.bytes {
				t.Errorf("shares add to %d, want %d", sum, tt.bytes)
			}
		})
	}
}
