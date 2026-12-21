package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mrRedSun/focus/internal/domain"
)

func TestReplayRange(t *testing.T) {
	loc, _ := time.LoadLocation("Europe/Berlin")
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, loc)
	r, err := replayRange("2026-12-20", "2026-12-21", loc, now)
	if err != nil {
		t.Fatal(err)
	}
	if r.From != domain.MinuteOf(time.Date(2026, 12, 20, 0, 0, 0, 0, loc)) || r.To != domain.MinuteOf(now)+1 {
		t.Fatalf("range = %v..%v", r.From.Time(), r.To.Time())
	}
	r, err = replayRange("2026-10-25", "2026-10-25", loc, now)
	if err != nil || r.Len() != 25*60 {
		t.Fatalf("fall-back day: %d minutes, %v", r.Len(), err)
	}
	for _, bad := range [][2]string{
		{"2026-12-21", "2026-12-20"}, {"x", "2026-12-20"}, {"2026-12-20", "y"},
		{"2026-10-01", "2026-12-20"}, {"2027-01-01", "2027-01-02"},
	} {
		if _, err := replayRange(bad[0], bad[1], loc, now); err == nil {
			t.Errorf("replayRange(%v) accepted", bad)
		}
	}
}

func TestRunUsage(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	for _, args := range [][]string{nil, {"bogus"}, {"serve", "-nope"}} {
		var usage usageError
		if err := run(args, log); !errors.As(err, &usage) {
			t.Errorf("run(%v) = %v, want a usage error", args, err)
		}
	}
	t.Setenv("FOCUS_CONFIG", "")
	t.Setenv("FOCUS_ROUTER_HOST", "")
	if err := run([]string{"serve"}, log); err == nil {
		t.Error("serve without configuration must fail")
	}
}

func TestHealthcheck(t *testing.T) {
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	defer ok.Close()
	if err := healthcheck(context.Background(), ok.URL); err != nil {
		t.Fatal(err)
	}
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(503) }))
	defer bad.Close()
	if err := healthcheck(context.Background(), bad.URL); err == nil {
		t.Fatal("503 accepted")
	}
}

func TestHealthURL(t *testing.T) {
	for in, want := range map[string]string{
		"":             "http://127.0.0.1:8080/healthz",
		":8080":        "http://127.0.0.1:8080/healthz",
		"0.0.0.0:9000": "http://127.0.0.1:9000/healthz",
		"garbage":      "http://127.0.0.1:8080/healthz",
	} {
		if got := healthURL(in); got != want {
			t.Errorf("healthURL(%q) = %q, want %q", in, got, want)
		}
	}
}
