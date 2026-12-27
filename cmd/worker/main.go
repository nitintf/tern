// Command worker runs Tern's background jobs: outbox cleanup and expired
// idempotency key deletion. Kafka consumers (cache purges, URL rescans)
// come later.
//
// It serves /healthz and /readyz on TERN_WORKER_HEALTH_ADDR so it can be
// probed like the other binaries. Locally: make run CMD=worker
package main

import (
	"cmp"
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

	"github.com/go-co-op/gocron/v2"
	"github.com/google/uuid"

	"github.com/nitintf/tern/internal/analytics"
	"github.com/nitintf/tern/internal/config"
	"github.com/nitintf/tern/internal/httpx"
	"github.com/nitintf/tern/internal/idempotency"
	"github.com/nitintf/tern/internal/kafkax"
	"github.com/nitintf/tern/internal/logging"
	"github.com/nitintf/tern/internal/outbox"
	"github.com/nitintf/tern/internal/purge"
	"github.com/nitintf/tern/internal/redisx"
	"github.com/nitintf/tern/internal/safety"
	"github.com/nitintf/tern/internal/store/postgres"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "tern-worker:", err)
		os.Exit(1)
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

	// Background jobs, run by gocron. Each runs once at start, then on its
	// interval. Jobs get a context that gocron cancels on shutdown.
	sched, err := gocron.NewScheduler(
		gocron.WithLogger(log.With("component", "scheduler")),
		gocron.WithStopTimeout(10*time.Second), // let a running job finish
	)
	if err != nil {
		return err
	}
	cleaner := &outbox.Cleaner{
		Store:     st,
		Log:       log.With("job", "outbox-cleanup"),
		Retention: cfg.OutboxRetention,
		Slot:      cfg.DebeziumSlot,
	}
	// The daily rescan of active links' URLs. It needs a Safe Browsing
	// key; without one it doesn't run.
	var rescan func(context.Context) error
	if cfg.SafeBrowsingAPIKey != "" {
		rescan = (&safety.Rescanner{
			Store:        st,
			Checker:      safety.NewSafeBrowsing(string(cfg.SafeBrowsingAPIKey), safety.WithEndpoint(cmp.Or(cfg.SafeBrowsingEndpoint, safety.DefaultEndpoint))),
			Log:          log.With("job", "link-rescan"),
			RecheckAfter: cfg.SafetyRecheckAfter,
		}).RunOnce
	} else {
		log.Info("TERN_SAFE_BROWSING_API_KEY not set: links are not rescanned for malware or phishing")
	}
	jobs := []struct {
		name  string
		every time.Duration
		run   func(context.Context) error
	}{
		{"outbox-cleanup", cfg.OutboxCleanupInterval, cleaner.RunOnce},
		{"link-rescan", cfg.SafetyScanInterval, rescan},
		{"idempotency-purge", time.Hour, func(ctx context.Context) error {
			n, err := idempotency.Purge(ctx, st, time.Now())
			if err == nil {
				log.InfoContext(ctx, "expired idempotency keys deleted", "job", "idempotency-purge", "deleted", n)
			}
			return err
		}},
		{"session-purge", time.Hour, func(ctx context.Context) error {
			n, err := st.DeleteExpiredSessions(ctx, time.Now())
			if err != nil {
				return err
			}
			// Sign-in emails stay a day past expiry: the per-address
			// limit counts the last hour's.
			m, err := st.DeleteExpiredLoginTokens(ctx, time.Now().Add(-24*time.Hour))
			if err == nil {
				log.InfoContext(ctx, "expired sessions deleted", "job", "session-purge", "sessions", n, "login_tokens", m)
			}
			return err
		}},
	}
	for _, j := range jobs {
		if j.run == nil {
			continue
		}
		_, err := sched.NewJob(
			gocron.DurationJob(j.every),
			gocron.NewTask(j.run),
			gocron.WithName(j.name),
			gocron.WithStartAt(gocron.WithStartImmediately()),
			// A slow run is never overlapped by the next: the next tick is
			// skipped instead.
			gocron.WithSingletonMode(gocron.LimitModeReschedule),
			gocron.WithEventListeners(gocron.AfterJobRunsWithError(
				func(_ uuid.UUID, name string, err error) {
					log.Error("job failed", "job", name, "err", err)
				},
			)),
		)
		if err != nil {
			return fmt.Errorf("schedule %s: %w", j.name, err)
		}
	}
	sched.Start()

	// Kafka consumers. Each has its own consumer group, so a backlog of
	// clicks never delays a purge.
	rdb := redisx.NewCluster(redisx.Options{Addrs: cfg.Redis.Addrs, DialHost: cfg.Redis.DialHost, Timeout: time.Second})
	defer func() { _ = rdb.Close() }()
	ch, err := analytics.Open(ctx, string(cfg.ClickHouse.URL))
	if err != nil {
		return err
	}
	defer func() { _ = ch.Close() }()
	if err := analytics.EnsureSchema(ctx, ch); err != nil {
		return err
	}

	purger := purge.New(purge.Config{Redis: rdb, Edges: cfg.EdgePurgeURLs, Log: log.With("consumer", "purge")})
	clickLoader := analytics.NewConsumer(analytics.NewWriter(ch), log.With("consumer", "clicks"))
	consumers := []struct {
		name, topic string
		batch       int
		handle      kafkax.Handler
	}{
		{"purge", cfg.LinksTopic, 100, purger.Handle},
		// Big batches: ClickHouse prefers few large inserts.
		{"clicks", cfg.ClicksTopic, 10_000, clickLoader.Handle},
	}
	var consuming sync.WaitGroup
	for _, c := range consumers {
		client, err := kafkax.NewConsumer(cfg.Kafka.Brokers, cfg.GroupID+"-"+c.name, c.topic)
		if err != nil {
			return fmt.Errorf("kafka %s consumer: %w", c.name, err)
		}
		consuming.Go(func() {
			defer client.Close() // leaves the group, so partitions move at once
			kafkax.Consume(ctx, client, c.batch, log.With("consumer", c.name), c.handle)
		})
	}

	log.Info("started", "health_addr", cfg.HealthAddr, "env", cfg.Env,
		"links_topic", cfg.LinksTopic, "clicks_topic", cfg.ClicksTopic, "edges", len(cfg.EdgePurgeURLs),
		"outbox_retention", cfg.OutboxRetention, "outbox_cleanup_interval", cfg.OutboxCleanupInterval, "link_rescan", rescan != nil)

	select {
	case err := <-serveErr:
		_ = sched.Shutdown()
		return fmt.Errorf("health server: %w", err)
	case <-ctx.Done():
	}

	log.Info("shutting down")
	if err := sched.Shutdown(); err != nil { // cancels job contexts, waits for running jobs
		log.Warn("scheduler shutdown", "err", err)
	}
	consuming.Wait() // ctx is cancelled: each finishes its batch and stops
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
