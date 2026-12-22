// Package postgres stores links in Postgres. Writes go to the primary,
// reads to the replica.
//
// Queries live in queries/*.sql. sqlc turns them into the db package,
// which is generated: run `make generate` after changing a query or a
// migration, and never edit db/ by hand.
package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// NewPool opens a connection pool and checks that the database answers.
// appName shows up in pg_stat_activity, so you can see which binary holds
// which connections.
func NewPool(ctx context.Context, url string, maxConns int32, appName string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("postgres: invalid connection URL: %w", err)
	}
	cfg.MaxConns = maxConns
	cfg.MaxConnLifetime = time.Hour
	cfg.MaxConnIdleTime = 5 * time.Minute
	cfg.HealthCheckPeriod = 30 * time.Second
	cfg.ConnConfig.RuntimeParams["application_name"] = appName

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("postgres: open pool: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("postgres: database not reachable: %w", err)
	}
	return pool, nil
}

// Store reads and writes links. Writes always use the primary. Reads use
// the replica, which can lag the primary by a few milliseconds.
type Store struct {
	primary *pgxpool.Pool
	replica *pgxpool.Pool
}

// New returns a Store. If replica is nil, reads go to the primary too.
// The caller owns both pools and closes them on shutdown.
func New(primary, replica *pgxpool.Pool) *Store {
	if replica == nil {
		replica = primary
	}
	return &Store{primary: primary, replica: replica}
}

// Ping reports whether both databases answer. The /ready endpoint uses it.
func (s *Store) Ping(ctx context.Context) error {
	if err := s.primary.Ping(ctx); err != nil {
		return fmt.Errorf("postgres: primary: %w", err)
	}
	if err := s.replica.Ping(ctx); err != nil {
		return fmt.Errorf("postgres: replica: %w", err)
	}
	return nil
}
