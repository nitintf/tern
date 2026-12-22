// Command worker runs Tern's background jobs: outbox cleanup and expired
// idempotency key deletion. Kafka consumers (cache purges, URL rescans)
// come later.
//
// It serves /healthz and /readyz on TERN_WORKER_HEALTH_ADDR so it can be
// probed like the other binaries. Locally: make run CMD=worker
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/nitintf/tern/internal/config"
	"github.com/nitintf/tern/internal/httpx"
	"github.com/nitintf/tern/internal/idempotency"
	"github.com/nitintf/tern/internal/logging"
	"github.com/nitintf/tern/internal/outbox"
	"github.com/nitintf/tern/internal/store/postgres"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "tern-worker:", err)
		os.Exit(1)
	}
}

// every runs fn now and then every interval until ctx is cancelled. A
// failed run is logged and retried at the next tick.
func every(ctx context.Context, log *slog.Logger, job string, interval time.Duration, fn func(context.Context) error) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if err := fn(ctx); err != nil && ctx.Err() == nil {
			log.ErrorContext(ctx, "job failed", "job", job, "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load[config.Worker]()
	if err != nil {
		return err
	}
	jsonLogs := cfg.Env != config.EnvLocal
	log := logging.New(os.Stdout, jsonLogs, cfg.LogLevel).With("service", "worker")
	slog.SetDefault(log)

	pool, err := postgres.NewPool(ctx, string(cfg.Primary.URL), cfg.Primary.MaxConns, "tern-worker")
	if err != nil {
		return err
	}
	defer pool.Close()
	st := postgres.New(pool, nil)

	// Health endpoints, for Kubernetes probes.
	router := httpx.NewRouter(log, httpx.RouterOptions{
		JSONLogs: jsonLogs, Timeout: 5 * time.Second, MaxInFlight: 10,
	})
	router.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		if err := st.Ping(r.Context()); err != nil {
			httpx.WriteError(w, http.StatusServiceUnavailable, "not_ready", "database unreachable")
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})
	srv := &http.Server{
		Addr:              cfg.HealthAddr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}
	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.ListenAndServe() }()

	// Background jobs. Each runs once at start, then on its interval, and
	// stops when ctx is cancelled.
	var jobs sync.WaitGroup
	cleaner := &outbox.Cleaner{
		Store:     st,
		Log:       log.With("job", "outbox-cleanup"),
		Retention: cfg.OutboxRetention,
		Slot:      cfg.DebeziumSlot,
	}
	jobs.Go(func() { every(ctx, log, "outbox-cleanup", cfg.OutboxCleanupInterval, cleaner.RunOnce) })
	jobs.Go(func() {
		every(ctx, log, "idempotency-purge", time.Hour, func(ctx context.Context) error {
			n, err := idempotency.Purge(ctx, st, time.Now())
			if err == nil {
				log.InfoContext(ctx, "expired idempotency keys deleted", "job", "idempotency-purge", "deleted", n)
			}
			return err
		})
	})

	log.Info("started", "health_addr", cfg.HealthAddr, "env", cfg.Env,
		"outbox_retention", cfg.OutboxRetention, "outbox_cleanup_interval", cfg.OutboxCleanupInterval)

	select {
	case err := <-serveErr:
		stop()
		jobs.Wait()
		return fmt.Errorf("health server: %w", err)
	case <-ctx.Done():
	}

	log.Info("shutting down")
	jobs.Wait() // jobs see the cancelled ctx and finish their current step
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	if err := <-serveErr; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("health server: %w", err)
	}
	log.Info("stopped")
	return nil
}
