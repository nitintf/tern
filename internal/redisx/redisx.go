// Package redisx opens a Redis Cluster client with the settings every
// Tern binary uses.
package redisx

import (
	"context"
	"net"
	"time"

	"github.com/redis/go-redis/v9"
)

// Options are the cluster's seed nodes and how to reach them.
type Options struct {
	// Addrs are a few nodes to start from, as host:port. The client asks
	// them for the rest of the cluster.
	Addrs []string

	// DialHost, if set, replaces the host of every node the client
	// connects to, keeping the node's port. Locally the nodes announce
	// their Compose hostnames (redis-1 and so on), which your machine
	// cannot resolve, but each node has its own port published on
	// localhost. Leave it empty in production.
	DialHost string

	// Timeout bounds each command. A cache must answer fast or not at
	// all: when Redis is slow, falling back to Postgres beats waiting.
	Timeout time.Duration
}

// NewCluster returns a cluster client. It connects lazily, so it does not
// fail when Redis is down; the first command does. Close it on shutdown.
func NewCluster(o Options) *redis.ClusterClient {
	timeout := o.Timeout
	if timeout <= 0 {
		timeout = 100 * time.Millisecond
	}
	opts := &redis.ClusterOptions{
		Addrs:        o.Addrs,
		DialTimeout:  5 * timeout,
		ReadTimeout:  timeout,
		WriteTimeout: timeout,
		// One retry covers a MOVED reply during failover; more would only
		// add latency to a request that can fall back to Postgres.
		MaxRedirects: 3,
		MaxRetries:   1,
	}
	if o.DialHost != "" {
		d := &net.Dialer{Timeout: opts.DialTimeout, KeepAlive: 5 * time.Minute}
		opts.Dialer = func(ctx context.Context, network, addr string) (net.Conn, error) {
			if _, port, err := net.SplitHostPort(addr); err == nil {
				addr = net.JoinHostPort(o.DialHost, port)
			}
			return d.DialContext(ctx, network, addr)
		}
	}
	return redis.NewClusterClient(opts)
}
