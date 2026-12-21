package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/mrRedSun/focus/internal/config"
	"github.com/mrRedSun/focus/internal/domain"
	"github.com/mrRedSun/focus/internal/ledger"
	"github.com/mrRedSun/focus/internal/store"
)

// maxReplayDays matches raw-data retention; older raw minutes are gone.
const maxReplayDays = 31

// replay recomputes activity, charged minutes and would-be blocks for the
// local dates [from, to] from the stored raw minutes, using the current
// group settings. It is safe to run while the server is running.
func replay(ctx context.Context, cfg config.Config, from, to string, log *slog.Logger) error {
	r, err := replayRange(from, to, cfg.Location, time.Now())
	if err != nil {
		return usageError{err.Error()}
	}
	st, err := store.Open(ctx, cfg.Database)
	if err != nil {
		return err
	}
	defer st.Close()
	start := time.Now()
	now := domain.MinuteOf(time.Now())
	if err := ledger.New(st, cfg.Location).Recompute(ctx, r, now); err != nil {
		return err
	}
	log.Info("replay finished", "from", r.From.Time().In(cfg.Location).Format(time.DateTime),
		"to", r.To.Time().In(cfg.Location).Format(time.DateTime), "took", time.Since(start).Round(time.Millisecond).String())
	return nil
}

// replayRange turns inclusive local dates into a minute range that ends no
// later than the current minute.
func replayRange(from, to string, loc *time.Location, now time.Time) (domain.MinuteRange, error) {
	f, err := time.ParseInLocation(time.DateOnly, from, loc)
	if err != nil {
		return domain.MinuteRange{}, fmt.Errorf("-from must be a date (YYYY-MM-DD)")
	}
	t, err := time.ParseInLocation(time.DateOnly, to, loc)
	if err != nil {
		return domain.MinuteRange{}, fmt.Errorf("-to must be a date (YYYY-MM-DD)")
	}
	y, m, d := t.Date()
	end := time.Date(y, m, d+1, 0, 0, 0, 0, loc)
	if !end.After(f) {
		return domain.MinuteRange{}, fmt.Errorf("-to must not be before -from")
	}
	if end.Sub(f) > maxReplayDays*25*time.Hour {
		return domain.MinuteRange{}, fmt.Errorf("at most %d days per replay", maxReplayDays)
	}
	r := domain.MinuteRange{From: domain.MinuteOf(f), To: min(domain.MinuteOf(end), domain.MinuteOf(now)+1)}
	if r.Len() == 0 {
		return r, fmt.Errorf("the range is in the future")
	}
	return r, nil
}

// healthURL is the local health endpoint for a listen address such as
// ":8080" or "0.0.0.0:9000".
func healthURL(listen string) string {
	port := "8080"
	if _, p, err := net.SplitHostPort(listen); err == nil && p != "" {
		port = p
	}
	return "http://" + net.JoinHostPort("127.0.0.1", port) + "/healthz"
}

// healthcheck is for the container HEALTHCHECK (the runtime image has no
// shell or curl).
func healthcheck(ctx context.Context, url string) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("health endpoint answered %s", resp.Status)
	}
	return nil
}
