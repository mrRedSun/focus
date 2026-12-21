// Command focus is the home-network screen-time limiter server.
//
//	focus serve      [-config focus.yaml]
//	focus replay     [-config focus.yaml] -from YYYY-MM-DD -to YYYY-MM-DD
//	focus healthcheck [-url http://127.0.0.1:8080/healthz]  (port from FOCUS_LISTEN)
//	focus version
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	_ "time/tzdata" // timezones without relying on the image's zoneinfo

	"github.com/mrRedSun/focus/internal/config"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	slog.SetDefault(log)
	if err := run(os.Args[1:], log); err != nil {
		var usage usageError
		if errors.As(err, &usage) {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		log.Error("focus failed", "err", err)
		os.Exit(1)
	}
}

type usageError struct{ msg string }

func (e usageError) Error() string { return e.msg }

const usageText = `usage:
  focus serve       [-config path]
  focus replay      [-config path] -from YYYY-MM-DD -to YYYY-MM-DD
  focus healthcheck [-url http://127.0.0.1:8080/healthz]
  focus version`

func run(args []string, log *slog.Logger) error {
	if len(args) == 0 {
		return usageError{usageText}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	configPath := fs.String("config", os.Getenv("FOCUS_CONFIG"), "path to the YAML config file")
	switch args[0] {
	case "serve":
		if err := fs.Parse(args[1:]); err != nil {
			return usageError{err.Error()}
		}
		cfg, err := config.Load(*configPath, os.Getenv)
		if err != nil {
			return err
		}
		return serve(ctx, cfg, log)
	case "replay":
		from := fs.String("from", "", "first local date (YYYY-MM-DD)")
		to := fs.String("to", "", "last local date (YYYY-MM-DD), inclusive")
		if err := fs.Parse(args[1:]); err != nil {
			return usageError{err.Error()}
		}
		cfg, err := config.Load(*configPath, os.Getenv)
		if err != nil {
			return err
		}
		return replay(ctx, cfg, *from, *to, log)
	case "healthcheck":
		url := fs.String("url", healthURL(os.Getenv("FOCUS_LISTEN")), "health endpoint")
		if err := fs.Parse(args[1:]); err != nil {
			return usageError{err.Error()}
		}
		return healthcheck(ctx, *url)
	case "version":
		fmt.Println(version)
		return nil
	}
	return usageError{usageText}
}
