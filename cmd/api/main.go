// Command api serves the links API: create, read and disable short links.
//
// Configuration comes from environment variables; see .env.example.
// Locally: make run CMD=api
package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/alexedwards/scs/pgxstore"

	"github.com/nitintf/tern/internal/analytics"
	"github.com/nitintf/tern/internal/api"
	"github.com/nitintf/tern/internal/auth"
	"github.com/nitintf/tern/internal/config"
	"github.com/nitintf/tern/internal/email"
	"github.com/nitintf/tern/internal/httpx"
	"github.com/nitintf/tern/internal/logging"
	"github.com/nitintf/tern/internal/safety"
	"github.com/nitintf/tern/internal/shortcode"
	"github.com/nitintf/tern/internal/store/postgres"
)

const (
	// requestTimeout bounds every request, database calls included.
	requestTimeout = 5 * time.Second
	// maxInFlight caps concurrent requests; more wait, then get a 429.
	maxInFlight = 500
	// rateLimit is requests per minute per client IP, on any route.
	rateLimit = 600
	// createRateLimit is links created per minute per client IP.
	createRateLimit = 60
	// loginRateLimit is login and signup attempts per minute per client IP.
	loginRateLimit = 10
)

func main() {
	if err := run(); err != nil {
		// The logger may not exist yet, so write plainly.
		fmt.Fprintln(os.Stderr, "tern-api:", err)
		os.Exit(1)
	}
}

// run wires the dependencies by hand, in the order they are needed, and
// returns when the server stops. Deferred calls clean up in reverse order.
func run() error {
	// ctx is cancelled on Ctrl+C or SIGTERM (what Kubernetes sends).
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load[config.API]()
	if err != nil {
		return err
	}
	jsonLogs := cfg.Env != config.EnvLocal
	log := logging.New(os.Stdout, jsonLogs, cfg.LogLevel).With("service", "api")
	slog.SetDefault(log) // for libraries that log through slog's default

	publicURL, err := url.Parse(cfg.PublicURL)
	if err != nil {
		return fmt.Errorf("TERN_PUBLIC_URL: %w", err)
	}

	pool, err := postgres.NewPool(ctx, string(cfg.Primary.URL), cfg.Primary.MaxConns, "tern-api")
	if err != nil {
		return err
	}
	defer pool.Close()
	// The API only has the primary: a link it just created must be
	// readable straight away, which a replica cannot promise.
	st := postgres.New(pool, nil)

	blockSize, err := st.CodeBlockSize(ctx)
	if err != nil {
		return err
	}
	ids, err := shortcode.NewAllocator(st, blockSize, log)
	if err != nil {
		return err
	}

	// Sessions live in the sessions table. pgxstore deletes expired rows
	// every 5 minutes.
	sessionStore := pgxstore.NewWithCleanupInterval(pool, 5*time.Minute)
	defer sessionStore.StopCleanup()
	mailer, err := email.New(email.Config{
		Driver:       cfg.Email.Driver,
		From:         cfg.Email.From,
		ResendAPIKey: string(cfg.Email.ResendAPIKey),
	}, log.With("component", "email"))
	if err != nil {
		return err
	}
	authSvc, err := auth.New(auth.Config{
		Store:  st,
		Mailer: mailer,
		Sessions: auth.NewSessions(sessionStore, auth.SessionConfig{
			Lifetime:    cfg.Auth.SessionLifetime,
			IdleTimeout: cfg.Auth.IdleTimeout,
			Secure:      cfg.Auth.CookieSecure,
		}),
		Log: log,
		Providers: auth.NewProviders(auth.OAuthConfig{
			CallbackBaseURL:    cfg.Auth.BaseURL,
			GoogleClientID:     cfg.Auth.GoogleClientID,
			GoogleClientSecret: string(cfg.Auth.GoogleClientSecret),
			GitHubClientID:     cfg.Auth.GitHubClientID,
			GitHubClientSecret: string(cfg.Auth.GitHubClientSecret),
		}),
		SuccessURL:     cfg.Auth.SuccessURL,
		LoginRateLimit: loginRateLimit,
		TrustedOrigins: cfg.Auth.TrustedOrigins,
	})
	if err != nil {
		return err
	}

	// Click stats are optional: without ClickHouse the dashboard says
	// stats aren't recorded, and everything else works.
	var stats api.StatsReader
	if cfg.ClickHouse.URL != "" {
		ch, err := analytics.Open(ctx, string(cfg.ClickHouse.URL))
		if err != nil {
			log.Warn("clickhouse not reachable; serving no stats until restart", "err", err)
		} else {
			defer func() { _ = ch.Close() }()
			stats = analytics.NewReader(ch)
		}
	}

	// Without a key, new links are not checked here; the worker's rescan
	// is the only check, if it has a key.
	var checker safety.Checker
	if cfg.SafeBrowsingAPIKey != "" {
		checker = safety.NewSafeBrowsing(string(cfg.SafeBrowsingAPIKey), safety.WithEndpoint(cmp.Or(cfg.SafeBrowsingEndpoint, safety.DefaultEndpoint)))
	} else {
		log.Info("TERN_SAFE_BROWSING_API_KEY not set: new links are not checked for malware or phishing")
	}

	h := api.New(api.Deps{
		Store:           st,
		IDs:             ids,
		Codes:           shortcode.New(cfg.ShortcodeKeys),
		PublicURL:       publicURL,
		Log:             log,
		Sessions:        authSvc.Middleware,
		Idempotency:     st,
		Stats:           stats,
		Safety:          checker,
		CreateRateLimit: createRateLimit,
	})
	router := httpx.NewRouter(log, httpx.RouterOptions{
		JSONLogs:       jsonLogs,
		Timeout:        requestTimeout,
		TrustedProxies: cfg.HTTP.TrustedProxies,
		RateLimit:      rateLimit,
		MaxInFlight:    maxInFlight,
	})
	h.Mount(router)
	authSvc.Mount(router)

	srv := &http.Server{
		Addr:              cfg.HTTP.Addr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second, // slow clients cannot hold connections open
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      requestTimeout + 5*time.Second,
		IdleTimeout:       60 * time.Second,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}

	serveErr := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", cfg.HTTP.Addr, "env", cfg.Env,
			"public_url", cfg.PublicURL, "id_block_size", blockSize)
		serveErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		return fmt.Errorf("server: %w", err) // e.g. the port is taken
	case <-ctx.Done():
	}

	// Graceful shutdown in two steps. First fail /readyz and keep serving
	// for DrainDelay, so the load balancer notices and stops sending new
	// requests. Then stop accepting connections and let requests in
	// flight finish, for up to ShutdownTimeout.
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
