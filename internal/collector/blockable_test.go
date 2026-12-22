package collector

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"testing"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/router/routertest"
)

func TestPollPublishesBlockableAddressesAndKicks(t *testing.T) {
	h := newHarness(t)
	h.set.BlockMinSightings, h.set.BlockMaxAddresses = 3, 10
	h.c = h.newCollector()
	kicks := 0
	h.c.OnPoll(func() { kicks++ })
	if _, ok := h.c.Blockable(); ok {
		t.Fatal("blockable before the first poll")
	}
	ctx := context.Background()

	h.fake.Push(routertest.Step{Err: errors.New("router down")})
	if err := h.c.Poll(ctx); err == nil {
		t.Fatal("no error")
	}
	if _, ok := h.c.Blockable(); ok || kicks != 0 {
		t.Fatalf("a failed poll published addresses or kicked (kicks %d)", kicks)
	}

	ans := answer(t, "www.reddit.com", answerRR{name: "www.reddit.com", a: fastly})
	var log string
	for i := range 3 {
		log += logLine(t0.Add(time.Duration(i-10)*time.Minute), phoneIP, "www.reddit.com", ans)
	}
	h.fake.Push(routertest.Step{Snapshot: snapshot(t0, 0, log)})
	if err := h.c.Poll(ctx); err != nil {
		t.Fatal(err)
	}
	got, ok := h.c.Blockable()
	groups, _ := h.s.ListGroups(ctx)
	var reddit domain.GroupID
	for _, g := range groups {
		if g.Name == "Reddit" {
			reddit = g.ID
		}
	}
	if !ok || !slices.Equal(got[reddit], []netip.Addr{netip.MustParseAddr(fastly)}) || kicks != 1 {
		t.Fatalf("blockable %v ok %v kicks %d", got, ok, kicks)
	}
}
