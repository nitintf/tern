# The redirect path

`cmd/redirect` answers `GET /{code}` with a `302` to the link's destination. It handles almost all of Tern's traffic, so it is built to rarely touch the database.

## Where a lookup goes

```
request ─▶ CDN edge (Varnish locally) ─▶ memory ─▶ Redis Cluster ─▶ Postgres replica
            ~60s per redirect            30s       10 min           source of truth
```

1. **Memory** (`internal/cache`): an LRU in each process, 100,000 entries by default. A hit is a map lookup under a mutex, about 45 ns. It is split into 64 shards, each with its own lock, so goroutines serving different codes rarely wait on each other.
2. **Redis Cluster**: shared by every redirect instance, so a link one instance read from Postgres is a Redis hit for the others. Keys are `tern:link:v2:<code>`, values small JSON (`{"u":"https://...","i":148001,"o":43}`: URL, link ID, owner).
3. **The Postgres replica**: the source of truth. The service never writes, so it never connects to the primary.

Every layer stores **what the lookup found**, not the answer: the URL, the expiry time, whether the link is disabled. The status (302, or 410 for expired) is worked out per request, so a cached entry never goes stale just because time passed.

**Misses are cached too**, for less time (5 seconds in memory, 15 in Redis, 10 at the edge). A code that doesn't exist reaches Postgres about once per instance every few seconds, not on every request. The time is short because a miss can turn into a link at any moment: someone creates that custom alias, or the replica catches up on a link created a few milliseconds ago.

**Codes that can't exist** (`favicon.ico`, `/wp-login.php`, anything over 50 characters) get a 404 before any cache is asked.

**Redis TTLs have ±10% jitter.** Links cached in the same second would otherwise expire in the same second and send a burst of lookups to Postgres together.

## Singleflight

When an entry expires under load, hundreds of requests can miss memory for the same code at the same moment. `golang.org/x/sync/singleflight` lets one of them ask Redis and Postgres; the rest wait for its answer. `TestResolveSharesOneLookup` sends 50 concurrent misses and checks Postgres is read once.

The shared lookup runs on its own context, not the first caller's. If that client disconnects, the others waiting on the lookup still get their answer.

## When something fails

| Fails             | What happens                                                                                                                                                                              |
| ----------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| A Redis node      | Each Redis call has a 50 ms deadline. After a failure, Redis is skipped for 1 second (a minimal circuit breaker) and lookups go straight to Postgres. One warning is logged per 10 seconds. |
| All of Redis      | The same: slower, not broken. `/readyz` doesn't check Redis, so instances keep taking traffic.                                                                                            |
| The replica       | Codes in memory or Redis keep working. Others get an uncached `503` with `Retry-After: 5`, and `/readyz` fails.                                                                           |
| The redirect tier | The CDN keeps serving its copies, stale for up to an hour (Varnish `grace`).                                                                                                              |

Errors are never cached: the next request tries again.

## When a link changes

Every cache would keep a disabled link redirecting until its copy expired: up to about 12 minutes. Instead, the worker purges it (`internal/purge`):

```
DELETE /links/x ─▶ links + outbox row ─▶ Debezium ─▶ tern.link ─▶ worker
                     (one transaction)                               │
        ┌────────────────────────────┬───────────────────────────────┤
        ▼                            ▼                               ▼
  DEL tern:link:v2:x     PUBLISH tern:link:invalidate x       PURGE /x on each edge
   (Redis)                (every redirect drops x from memory)  (Varnish; Cloudflare's API in production)
```

Measured locally: a disabled link answered 410 **0.68 seconds** after the `DELETE`.

- Created links are purged too, because the code may be cached as "not found" from a visit before it existed.
- **Each purge runs twice**, the second time 5 seconds later. Events come from the primary, but redirects read the replica. A redirect that misses right after the first purge can read the old row from a replica a few milliseconds behind, and cache it again. The second purge clears that ("delayed double delete").
- A redirect instance that loses its Redis connection misses the messages sent meanwhile. Its memory entries still expire within 30 seconds.
- An edge that can't be purged is logged, not retried forever: edges keep a redirect for 60 seconds at most.
- Redis failing **is** retried: the consumer doesn't commit the batch, so it runs again.

## Clicks

Each `GET` answered with a 302 publishes a click to the `tern.clicks` topic (`internal/clicks`). `HEAD` requests (link checkers) and 404s and 410s don't. Publishing never waits: clicks are buffered and sent in batches of up to 20 ms. When 50,000 are waiting, because Kafka is down or slow, new ones are dropped and counted. A redirect is never slower because of analytics.

Kafka is optional for this service: without `TERN_KAFKA_BROKERS` it redirects the same and records nothing. See [analytics.md](analytics.md) for the rest of the way.

## Targeting

A link can send some visitors elsewhere: an iOS URL, an Android URL, and up to 50 countries with their own URL (`internal/link/targets.go`). The order is iOS, then Android, then country, then the link's URL. Device wins over country because an app store link is the more specific answer: someone on an iPhone in Germany wants the App Store, not the German website. Every target URL goes through the same checks as the main one, Safe Browsing included, and the rescan covers them.

Country comes from the CDN header (see [analytics.md](analytics.md)); without it, country targets never match.

**The edge cache.** A plain link's 302 is cached by the CDN and Varnish, so most visits never reach this service. A targeted link can't be: the first visitor's answer would be served to everyone. Its 302 is sent with `Cache-Control: private, max-age=60`, which lets the browser keep it and tells shared caches not to. So targeted links cost one request to this service per visitor. Varying the cache on `User-Agent` would split it into thousands of copies, one per browser version, which is no cache at all.

## Load test

```bash
make loadtest-seed N=10000      # links lt-0 to lt-9999, no owner
make run CMD=redirect           # or make dev
make loadtest VUS=50 DURATION=30s
make loadtest-clean
```

k6 runs in Docker. Traffic is skewed the way clicks are (about half the requests go to the top 10% of links), and 5% of requests ask for codes that don't exist. The `answered_by_*` counters come from the `X-Tern-Cache` response header. `TERN_REDIRECT_CACHE_SIZE=0` turns memory off and `TERN_REDIRECT_USE_REDIS=false` turns Redis off, to measure the layers behind them.

Measured on an Apple Silicon laptop, 50 virtual users for 30 seconds, k6 and every container on the same machine:

| Layers on                 | Requests/s | p50     | p95     | p99     | Errors |
| ------------------------- | ---------- | ------- | ------- | ------- | ------ |
| memory, Redis, Postgres   | 33,900     | 1.13 ms | 3.73 ms | 6.72 ms | 0      |
| Redis, Postgres           | 19,200     | 2.33 ms | 4.50 ms | 6.22 ms | 0      |
| Postgres only             | 11,600     | 4.20 ms | 5.54 ms | 7.43 ms | 0      |

What the numbers say:

- With memory on, 94% of requests never leave the process. The first row is limited by k6 and Docker's network more than by the service: k6 shares the machine's cores.
- Nearly all of the remaining Postgres reads in the first row are the 5% random missing codes. Each one is new, so no cache can help. A flood of random codes is the real threat to the database; rate limits at the edge are the defence, not caching.
- Postgres alone holds up better than you might expect, because singleflight folds concurrent reads of the same hot code into one query. Without that, it would be one query per request.
