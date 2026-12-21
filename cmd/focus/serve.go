package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/mrRedSun/focus/internal/attribution"
	"github.com/mrRedSun/focus/internal/catalogue"
	"github.com/mrRedSun/focus/internal/collector"
	"github.com/mrRedSun/focus/internal/config"
	"github.com/mrRedSun/focus/internal/httpapi"
	"github.com/mrRedSun/focus/internal/ledger"
	"github.com/mrRedSun/focus/internal/router/sshlink"
	"github.com/mrRedSun/focus/internal/service"
	"github.com/mrRedSun/focus/internal/store"
	"github.com/mrRedSun/focus/internal/webui"
)

const shutdownTimeout = 10 * time.Second

func serve(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	st, err := store.Open(ctx, cfg.Database)
	if err != nil {
		return err
	}
	defer st.Close()
	if seeded, err := st.SeedGroups(ctx, catalogue.Seed(), time.Now()); err != nil {
		return err
	} else if seeded {
		log.Info("seeded the default groups")
	}

	signer, err := sshlink.LoadSigner(cfg.Router.KeyFile)
	if err != nil {
		return err
	}
	link := sshlink.New(sshlink.Config{
		Addr:    net.JoinHostPort(cfg.Router.Host, strconv.Itoa(cfg.Router.Port)),
		User:    cfg.Router.User,
		Signer:  signer,
		HostKey: cfg.Router.KnownHostKey,
		Timeout: cfg.Router.Timeout,
	})
	defer link.Close()

	led := ledger.New(st, cfg.Location)
	col := collector.New(link, st, led, collector.Settings{
		PollInterval:     cfg.PollInterval,
		ClientNets:       cfg.ClientNets,
		WireGuardNets:    cfg.WireGuardNets,
		LocalNets:        cfg.LocalNets,
		AddressHold:      cfg.AddressHold,
		BackfillWindow:   cfg.BackfillWindow,
		BackfillMaxFlows: cfg.BackfillMaxFlows,
		SharedFallback:   cfg.Shared.Fallback,
		Shared: attribution.SharedSettings{
			Retention: cfg.Shared.Retention, MinSightings: cfg.Shared.MinSightings, MaxEntries: cfg.Shared.MaxEntries,
		},
	}, log.With("component", "collector"))

	now := time.Now
	handler := httpapi.New(httpapi.Services{
		People:    service.NewPeople(st, now),
		Devices:   service.NewDevices(st, col, cfg.ClientNets, now),
		Groups:    service.NewGroups(st, now),
		Dashboard: service.NewDashboard(st, led, cfg.Location, now),
		Status:    service.NewStatus(st, service.StatusSettings{PollInterval: cfg.PollInterval, SharedFallback: cfg.Shared.Fallback}, now),
	}, httpapi.Options{TrustedProxies: cfg.TrustedProxies, Timezone: cfg.Location.String(), UI: webui.Handler()})

	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    32 << 10,
	}
	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	if cfg.NotifierURL != "" {
		log.Info("notifier.url is set but not used in shadow mode")
	}
	log.Info("focus started", "version", version, "listen", ln.Addr().String(), "poll_interval", cfg.PollInterval.String(), "mode", "shadow")

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		col.Run(ctx)
	}()
	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ln) }()

	select {
	case <-ctx.Done():
	case err := <-serveErr:
		if !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("http server: %w", err)
		}
	}
	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	err = srv.Shutdown(shutdownCtx)
	wg.Wait() // the collector stops when ctx is done
	return err
}
