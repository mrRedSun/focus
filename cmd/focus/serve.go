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
	"github.com/mrRedSun/focus/internal/enforce"
	"github.com/mrRedSun/focus/internal/game"
	"github.com/mrRedSun/focus/internal/httpapi"
	"github.com/mrRedSun/focus/internal/ledger"
	"github.com/mrRedSun/focus/internal/mdns"
	"github.com/mrRedSun/focus/internal/recognise"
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
	linkCfg := sshlink.Config{
		Addr:    net.JoinHostPort(cfg.Router.Host, strconv.Itoa(cfg.Router.Port)),
		User:    cfg.Router.User,
		Signer:  signer,
		HostKey: cfg.Router.KnownHostKey,
		Timeout: cfg.Router.Timeout,
	}
	link := sshlink.New(linkCfg)
	defer link.Close()
	// Applies use their own connection, so a slow or failing apply never
	// delays or drops snapshot collection. It connects on the first apply,
	// which only happens once a group is enforced.
	applyLink := sshlink.New(linkCfg)
	defer applyLink.Close()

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
		BlockMinSightings: cfg.BlockMinSightings,
		BlockMaxAddresses: enforce.MaxAddressesPerGroup,
	}, log.With("component", "collector"))

	now := time.Now
	runner := enforce.NewRunner(st, led, col, applyLink, enforce.Settings{
		Refresh:  enforce.RefreshFor(cfg.PollInterval),
		Interval: cfg.PollInterval,
	}, log.With("component", "enforcement"), now)
	devices := service.NewDevices(st, col, cfg.ClientNets, now)
	devices.OnChange(runner.Kick)
	recogniser := recognise.NewRunner(st, devices, mdns.NewProber(), col, log.With("component", "recognition"))
	col.OnPoll(func() {
		runner.Kick()
		if cfg.Recognition {
			recogniser.Kick()
		}
	})
	groups := service.NewGroups(st, now)
	groups.OnChange(runner.Kick)
	handler := httpapi.New(httpapi.Services{
		People:    service.NewPeople(st, now),
		Devices:   devices,
		Groups:    groups,
		Dashboard: service.NewDashboard(st, led, cfg.Location, now).WithEnforcement(runner),
		Status: service.NewStatus(st, service.StatusSettings{
			PollInterval: cfg.PollInterval, SharedFallback: cfg.Shared.Fallback, BlockMinSightings: cfg.BlockMinSightings,
		}, now).WithEnforcement(runner),
		Games: service.NewGames(st, led, runner, []game.Game{game.NewMultiplication()}, cfg.Location,
			log.With("component", "games"), now, uint64(time.Now().UnixNano())),
	}, httpapi.Options{TrustedProxies: cfg.TrustedProxies, AdminUsers: cfg.AdminUsers, Timezone: cfg.Location.String(), UI: webui.Handler()})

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
	if len(cfg.AdminUsers) == 0 {
		log.Warn("proxy.admin_users is empty: every dashboard user can change people, devices and groups")
	}
	if cfg.NotifierURL != "" {
		log.Info("notifier.url is set but not used yet")
	}
	log.Info("focus started", "version", version, "listen", ln.Addr().String(), "poll_interval", cfg.PollInterval.String())

	var wg sync.WaitGroup
	wg.Go(func() { col.Run(ctx) })
	wg.Go(func() { runner.Run(ctx) })
	wg.Go(func() { recogniser.Run(ctx) }) // idle unless recognition is on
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
	wg.Wait() // the collector and the runners stop when ctx is done
	return err
}
