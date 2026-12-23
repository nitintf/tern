// Command redirect serves short links: GET /{code} answers 302 to the
// link's destination. It is the hot path, so it only reads: memory, then
// Redis Cluster, then the Postgres replica.
//
// Configuration comes from environment variables; see .env.example.
// Locally: make run CMD=redirect
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/nitintf/tern/internal/cache"
	"github.com/nitintf/tern/internal/config"
	"github.com/nitintf/tern/internal/httpx"
	"github.com/nitintf/tern/internal/logging"
	"github.com/nitintf/tern/internal/redirect"
	"github.com/nitintf/tern/internal/redisx"
	"github.com/nitintf/tern/internal/store/postgres"
)

const (
	// requestTimeout bounds every request. A redirect takes milliseconds;
	// this only stops a stuck one from holding a slot.
	requestTimeout = 2 * time.Second
	// lookupTimeout bounds one shared Redis and Postgres lookup.
	lookupTimeout = time.Second
	// redisTimeout bounds each Redis command. Past it, Postgres is faster.
	redisTimeout = 50 * time.Millisecond
	// maxInFlight caps concurrent requests; more wait, then get a 429.
	// Most are answered from memory, so this can be high.
	maxInFlight = 5000
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "tern-redirect:", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load[config.Redirect]()
	if err != nil {
		return err
	}
	jsonLogs := cfg.Env != config.EnvLocal
	log := logging.New(os.Stdout, jsonLogs, cfg.LogLevel).With("service", "redirect")
	slog.SetDefault(log)

	// The replica only: this service never writes. A link created a
	// moment ago may not have reached it yet, which reads as a miss.
	pool, err := postgres.NewPool(ctx, string(cfg.Replica.URL), cfg.Replica.MaxConns, "tern-redirect")
	if err != nil {
		return err
	}
	defer pool.Close()
	st := postgres.New(pool, nil)

	rc := redirect.ResolverConfig{
		Links:         st,
		TTLs:          redirect.DefaultTTLs,
		LookupTimeout: lookupTimeout,
		RemoteTimeout: redisTimeout,
		Log:           log,
	}
	if cfg.CacheSize > 0 {
		rc.Memory = cache.New[redirect.Lookup](cfg.CacheSize)
	}
	if cfg.UseRedis {
		rdb := redisx.NewCluster(redisx.Options{Addrs: cfg.Redis.Addrs, DialHost: cfg.Redis.DialHost, Timeout: redisTimeout})
		defer func() { _ = rdb.Close() }()
		// Redis being down is not fatal: lookups fall through to Postgres.
		pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		if err := rdb.Ping(pingCtx).Err(); err != nil {
			log.Warn("redis not reachable; serving from postgres until it is", "err", err)
		}
		cancel()
		rc.Remote = redirect.NewRedisCache(rdb)
	}

	h := redirect.New(redirect.Deps{
		Resolver: redirect.NewResolver(rc),
		DB:       st,
		HomeURL:  cfg.HomeURL,
		Log:      log,
	})
	router := httpx.NewRouter(log, httpx.RouterOptions{
		JSONLogs:       jsonLogs,
		Timeout:        requestTimeout,
		TrustedProxies: cfg.HTTP.TrustedProxies,
		MaxInFlight:    maxInFlight,
		// No per-IP limit: in production every request arrives from a few
		// CDN addresses. Log only failures; clicks will be counted as
		// events, not log lines.
		SkipLog: func(_ *http.Request, status int) bool { return status < 500 },
	})
	h.Mount(router)

	srv := &http.Server{
		Addr:              cfg.HTTP.Addr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      requestTimeout + 2*time.Second,
		IdleTimeout:       120 * time.Second,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}

	serveErr := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", cfg.HTTP.Addr, "env", cfg.Env,
			"memory_cache", cfg.CacheSize, "redis", cfg.UseRedis)
		serveErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		return fmt.Errorf("server: %w", err)
	case <-ctx.Done():
	}

	// As in cmd/api: fail /readyz, keep serving for DrainDelay, then
	// finish requests in flight.
	h.Drain()
	log.Info("draining", "delay", cfg.HTTP.DrainDelay)
	time.Sleep(cfg.HTTP.DrainDelay)

	log.Info("shutting down", "timeout", cfg.HTTP.ShutdownTimeout)
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.HTTP.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	if err := <-serveErr; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("server: %w", err)
	}
	log.Info("stopped")
	return nil
}
