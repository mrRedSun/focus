package collector

import (
	"context"
	"testing"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
)

func devvitAnswer(t *testing.T, at time.Time, client, addr string) string {
	t.Helper()
	return logLine(at, client, "webview.devvit.net", answer(t, "webview.devvit.net", answerRR{name: "webview.devvit.net", a: addr}))
}

// withoutDomain removes a suffix from a group, as the catalogue was before
// devvit.net was added.
func (h *harness) withoutDomain(t *testing.T, g domain.Group, suffix string) domain.Group {
	t.Helper()
	var kept []domain.DomainRule
	for _, d := range g.Domains {
		if d.Suffix != suffix {
			kept = append(kept, d)
		}
	}
	g.Domains = kept
	if err := h.s.UpdateGroup(context.Background(), g, t0); err != nil {
		t.Fatal(err)
	}
	return g
}

// The live bug: Reddit's webview.devvit.net answers the same Fastly
// addresses as www.reddit.com. Outside the catalogue, every lookup of it
// made the addresses ambiguous, per device and in the shared table, and a
// Reddit session counted 0 minutes. Adding devvit.net to the group heals
// both tables at the next poll, including the live flow.
func TestUnknownSiblingDomainCollisionHealsWhenAddedToTheGroup(t *testing.T) {
	h := newHarness(t)
	h.claim(t)
	ctx := context.Background()
	reddit := h.withoutDomain(t, h.group(t, "Reddit"), "devvit.net")
	var f feed
	lines := learn(t, t0, fastly) + devvitAnswer(t, t0.Add(-30*time.Second), phoneIP, fastly)
	h.poll(t, f.snap(t0, lines, flowLine(phoneIP, fastly, 5000, 0), flowLine(vpnIP, fastly, 5001, 0)))
	h.poll(t, f.snap(t0.Add(time.Minute), "", flowLine(phoneIP, fastly, 5000, 600_000), flowLine(vpnIP, fastly, 5001, 600_000)))

	if b, _, amb := sum(h.usage(t, reddit)); b != 0 || amb != 600_000 {
		t.Fatalf("before: bytes %d ambiguous %d", b, amb)
	}
	if rows := h.vpnUsage(t, reddit); len(rows) != 0 {
		t.Fatalf("vpn counted through an ambiguous shared address: %+v", rows)
	}
	cols, _ := h.s.Collisions(ctx)
	if cols[0].Name != "Reddit" || len(cols[0].Causes) != 1 || cols[0].Causes[0].Domain != "devvit.net" ||
		cols[0].Causes[0].Addresses != 1 || cols[0].Causes[0].Kind != domain.CollisionOther {
		t.Fatalf("collisions = %+v", cols)
	}
	if stats, _ := h.s.SharedSummary(ctx); stats[0].Exclusive != 0 || stats[0].Ambiguous != 1 {
		t.Fatalf("summary = %+v", stats)
	}

	// The owner adds the missing domain. No new lookup is needed.
	reddit.Domains = append(reddit.Domains, domain.DomainRule{Suffix: "devvit.net", Class: domain.ClassStrong})
	if err := h.s.UpdateGroup(ctx, reddit, t0); err != nil {
		t.Fatal(err)
	}
	h.poll(t, f.snap(t0.Add(2*time.Minute), "", flowLine(phoneIP, fastly, 5000, 1_200_000), flowLine(vpnIP, fastly, 5001, 1_200_000)))

	phone, _ := h.s.DeviceByKey(ctx, domain.DeviceKey{Kind: domain.DeviceWiFi, Ident: phoneMAC})
	var phoneBytes int64
	for _, r := range h.usage(t, reddit) {
		if r.Device == phone.ID {
			phoneBytes += r.Bytes
		}
	}
	if phoneBytes != 600_000 {
		t.Fatalf("phone after heal: bytes %d (rows %+v)", phoneBytes, h.usage(t, reddit))
	}
	// The VPN peer's flow counts through the healed shared table, with the
	// bytes it waited with since the first poll.
	if b, s, _ := sum(h.vpnUsage(t, reddit)); b != 1_200_000 || s != 1_200_000 {
		t.Fatalf("vpn after heal: bytes %d shared %d", b, s)
	}
	cols, _ = h.s.Collisions(ctx)
	if len(cols[0].Causes) != 0 {
		t.Fatalf("collisions after heal = %+v", cols)
	}
	stored, _ := h.s.SharedAddresses(ctx)
	if len(stored) != 1 || len(stored[0].Causes) != 0 || !stored[0].OtherSeen.IsZero() || stored[0].Groups[0].Sightings != 3 {
		t.Fatalf("stored after heal = %+v", stored)
	}
}

// Causes survive a restart (the shared table is stored), and the first
// poll after a start heals against the current catalogue, so an edit just
// before a restart is not missed.
func TestHealAfterRestartUsesStoredCauses(t *testing.T) {
	h := newHarness(t)
	h.claim(t)
	ctx := context.Background()
	reddit := h.withoutDomain(t, h.group(t, "Reddit"), "devvit.net")
	var f feed
	h.poll(t, f.snap(t0, learn(t, t0, fastly)+devvitAnswer(t, t0.Add(-30*time.Second), strayIP, fastly)))
	if stored, _ := h.s.SharedAddresses(ctx); len(stored) != 1 || len(stored[0].Causes) != 1 {
		t.Fatalf("stored = %+v", stored)
	}

	reddit.Domains = append(reddit.Domains, domain.DomainRule{Suffix: "devvit.net", Class: domain.ClassStrong})
	if err := h.s.UpdateGroup(ctx, reddit, t0); err != nil {
		t.Fatal(err)
	}
	h.c = h.newCollector()
	h.poll(t, f.snap(t0.Add(time.Minute), "", flowLine(vpnIP, fastly, 5001, 0)))
	h.poll(t, f.snap(t0.Add(2*time.Minute), "", flowLine(vpnIP, fastly, 5001, 600_000)))
	if b, s, _ := sum(h.vpnUsage(t, reddit)); b != 600_000 || s != 600_000 {
		t.Fatalf("vpn after restart and heal: bytes %d shared %d", b, s)
	}
}

// Adding a strong name keeps the group's shared sightings; only removing
// one forgets them (TestChangedStrongNamesForgetTheGroup).
func TestAddingAStrongNameKeepsTheSharedTable(t *testing.T) {
	h := newHarness(t)
	h.claim(t)
	ctx := context.Background()
	reddit := h.group(t, "Reddit")
	var f feed
	h.poll(t, f.snap(t0, learn(t, t0, fastly)))
	reddit.Domains = append(reddit.Domains, domain.DomainRule{Suffix: "reddit.example", Class: domain.ClassStrong})
	if err := h.s.UpdateGroup(ctx, reddit, t0); err != nil {
		t.Fatal(err)
	}
	h.poll(t, f.snap(t0.Add(time.Minute), ""))
	if stats, _ := h.s.SharedSummary(ctx); stats[0].Exclusive != 1 {
		t.Fatalf("summary after adding a name = %+v", stats)
	}
}
