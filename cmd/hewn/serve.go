package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/thompson-ad/hewn/internal/authn"
	"github.com/thompson-ad/hewn/internal/mcpserver"
	"github.com/thompson-ad/hewn/internal/sqlite"
	"github.com/thompson-ad/hewn/internal/training"
)

// shutdownBudget is how long in-flight requests get after a signal; systemd
// waits TimeoutStopSec=15s (design §10.6).
const shutdownBudget = 10 * time.Second

// runServe migrates, then serves until ctx ends or SIGINT/SIGTERM arrives.
func runServe(ctx context.Context, cfg config, stderr io.Writer) error {
	if err := cfg.validateServe(); err != nil {
		return err
	}
	log := slog.New(slog.NewJSONHandler(stderr, &slog.HandlerOptions{Level: cfg.LogLevel}))

	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := sqlite.Open(ctx, cfg.DBPath)
	if err != nil {
		return err
	}
	defer func() {
		if err := db.Close(); err != nil {
			log.Error("close database", "error", err.Error())
		}
	}()
	res, err := db.Migrate(ctx, snapshotDir(cfg.DBPath))
	switch {
	case errors.Is(err, sqlite.ErrSchemaAhead):
		// A rollback: migrations are additive, so this binary still works (design §10.3).
		log.Warn("database schema is ahead of this binary; carrying on", "error", err.Error())
	case err != nil:
		return fmt.Errorf("migrate: %w", err)
	case res.From != res.To:
		log.Info("migrated", "from", res.From, "to", res.To, "snapshot", res.Snapshot)
	}

	lib, err := training.LoadLibrary()
	if err != nil {
		return fmt.Errorf("movement library: %w", err)
	}

	ac := authn.Config{Issuer: cfg.Issuer, Audience: cfg.Audience, JWKSURL: cfg.JWKSURL, Log: log}
	if cfg.Env == envDevelopment {
		ac.DevToken, ac.DevSubject = cfg.DevToken, cfg.DevSubject
	}
	verifier, err := authn.New(ctx, ac)
	if err != nil {
		return err
	}

	handler := mcpserver.New(mcpserver.Config{
		Version:             version(),
		PublicURL:           cfg.PublicURL,
		Issuer:              cfg.Issuer,
		LocalhostProtection: cfg.Env == envDevelopment,
		RateBurst:           cfg.RateBurst,
		RatePerSecond:       cfg.RatePerSecond,
		ConfirmWithHost:     cfg.ConfirmWithHost,
	}, db, lib, verifier.Verify, nil, log)

	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
		BaseContext:       func(net.Listener) context.Context { return context.WithoutCancel(ctx) },
	}
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", cfg.Addr)
	if err != nil {
		return err
	}
	log.Info("listening", "addr", ln.Addr().String(), "version", version(), "env", cfg.Env, "public_url", cfg.PublicURL,
		"confirm_with_host", cfg.ConfirmWithHost)

	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ln) }()

	select {
	case err := <-serveErr:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}
	stop() // a second signal now kills the process at once
	log.Info("shutting down", "cause", context.Cause(ctx).Error())
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownBudget)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	log.Info("stopped")
	return nil
}
