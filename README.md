<p align="center">
  <img src="docs/images/logo.png" width="96" height="96" alt="Tern logo: a T with swept wings and a forked tail">
</p>

<h1 align="center">Tern</h1>

<p align="center">
  A URL shortener in Go, built the way it would be built for a lot of traffic.<br>
  A personal project for learning Go and system design.
</p>

---

## What this is

Tern (named after the Arctic tern, a seabird that flies from pole to pole every year, the longest migration of any animal) turns long URLs into short ones like `https://tern.example/ejQ3f0S` and redirects visitors to the original. That part is simple. The point of the project is everything around it: what changes when a shortener has to serve tens of thousands of redirects a second, survive a database or cache failure, and keep analytics without slowing redirects down.

**This is a learning project.** I'm using it to practise Go and the system design ideas that come up in real backends and in design interviews: caching layers, read replicas, the outbox pattern, change data capture, event streaming and analytics stores. A single Postgres database and one Go binary would serve a small shortener well. Tern is deliberately bigger, so each piece can be built, broken and understood. It isn't production software, and it's still in progress (see [Status](#status)).

If you're learning the same things, the code and the [design notes](docs/) are written to be read.

## Architecture

![Tern architecture: read path, write path and events](docs/images/architecture.png)

Tern is three Go binaries that share one module.

| Binary       | Job                                                                                                |
| ------------ | -------------------------------------------------------------------------------------------------- |
| `redirect` | The hot path. Looks a code up and answers `302`. Handles almost all traffic                      |
| `api`      | Creates and disables links. Validates URLs and checks them against Google Safe Browsing            |
| `worker`   | Consumes events: purges caches when a link is disabled, rescans URLs, loads clicks into ClickHouse |

**The read path** is built so most requests never reach the database. The CDN caches redirects for about a minute. Behind it, each redirect instance keeps a small in-process cache, then asks Redis Cluster, and only then reads a Postgres replica. When many requests miss on the same code at once, they share a single database read (singleflight). Recording a click is fire-and-forget into Kafka, so analytics never slow a redirect down.

**The write path** goes to the Postgres primary. The API inserts the link and an `outbox` row **in the same transaction**. Debezium reads committed outbox rows from the primary's write-ahead log and publishes them to Kafka. So an event exists if and only if the link was saved, even if a process crashes halfway.

**Events are Protobuf, defined in [`contracts/events/v1`](contracts/events/v1/link.proto).** That file is the contract every consumer reads, in any language. Go code is generated from it, and `buf breaking` fails a change that would break consumers. A change that can't stay compatible goes into a new `v2` package, published next to `v1` until every consumer has moved.

**Read and write sides fail separately.** If the primary goes down, links can't be created, but existing ones keep redirecting from the replicas and caches. If Redis goes down, redirects fall back to Postgres and get slower, not broken.

### Short codes

Codes are 7 characters of base62 (`0-9A-Za-z`), which gives about 3.5 trillion possible codes. They never collide and never need a uniqueness retry:

1. Each API instance reserves a block of 1,000 numbers from a Postgres sequence, so the database is touched once per thousand links.
2. Each number goes through a keyed Feistel permutation, so consecutive links don't get guessable consecutive codes.
3. The result is written as fixed-width base62.

The permutation is reversible, so distinct numbers always give distinct codes. [docs/short-codes.md](docs/short-codes.md) explains the birthday problem, why random codes and Snowflake IDs were rejected, and the limits of this approach.

## Local vs production

Locally, every piece runs in Docker on one machine, as small as it can be while still behaving like the real thing: a real replica, a real Redis Cluster that can fail over, real Debezium. In production, the same roles are filled by managed services spread across zones.

| Role                | Local (`docker-compose.local.yml`)                                             | Production                                                                                             |
| ------------------- | -------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------ |
| CDN                 | Two Varnish containers, `edge-1` and `edge-2`, standing in for two locations | Cloudflare or Fastly, purged through their API                                                         |
| Go services         | `make run` on your machine                                                     | Containers on Kubernetes with autoscaling. `redirect` runs in several regions                        |
| Postgres            | One primary and one streaming replica                                            | Managed Postgres (RDS, Cloud SQL) with a standby for automatic failover and read replicas in each zone |
| Cache               | Redis Cluster with 3 masters, plus 3 replicas with `--profile failover`        | Managed Redis Cluster (ElastiCache, Memorystore) across zones                                          |
| Events              | One Redpanda broker                                                              | Kafka or Redpanda, 3+ brokers, replication factor 3                                                    |
| Change data capture | One Debezium container                                                           | A Kafka Connect cluster                                                                                |
| Analytics           | One ClickHouse server                                                            | A ClickHouse cluster or ClickHouse Cloud                                                               |
| URL safety          | Google Safe Browsing, optional locally                                           | Google Web Risk, the commercial version of Safe Browsing                                               |
| Secrets             | `.env.local`                                                                   | A secrets manager                                                                                      |

The code doesn't change between the two. Every address and secret comes from environment variables.

## Getting started

You need Go 1.27+, Docker with Compose v2, and about 2 GB of free RAM for the stack.

```bash
git clone https://github.com/nitintf/tern.git && cd tern

# configuration: copy the template and generate your own short code keys
cp .env.example .env.local
openssl rand -hex 16 | sed -E 's/(.{8})(.{8})(.{8})(.{8})/\1,\2,\3,\4/'
# paste the output into TERN_SHORTCODE_KEYS in .env.local

make up            # start the local stack
make migrate-up    # create the tables on the primary; the replica follows
make test          # unit tests
make test-integration   # store tests against the real primary and replica
```

`make help` lists every target. The ones you'll use most:

| Command                     | What it does                                                         |
| --------------------------- | -------------------------------------------------------------------- |
| `make up` / `make down` | Start or stop the local stack. `make reset` also deletes its data  |
| `make up-failover`        | Start with Redis replicas, to practise failover                      |
| `make migrate-up`         | Apply database migrations ([goose](https://github.com/pressly/goose)) |
| `make generate`           | Regenerate Go code from SQL ([sqlc](https://sqlc.dev))                |
| `make check`              | Format check, lint, vet and tests with the race detector             |
| `make fuzz`               | Fuzz the short code and URL parsers                                  |

[docs/local-development.md](docs/local-development.md) lists every container and its port, and shows how to watch replication, trigger a Redis failover, register the Debezium connector and test the edge caches.

## Project layout

```
tern/
├── cmd/                      # one folder per binary: api, redirect, worker
├── internal/                 # code only this module can import
│   ├── analytics/            # ClickHouse: the clicks table, batch inserts, stats queries
│   ├── api/                  # links API handlers
│   ├── auth/                 # accounts, email sign-in links, OAuth login, sessions
│   ├── cache/                # in-process LRU cache with TTLs, sharded
│   ├── clicks/               # click events: encoding, unique-visitor hash, non-blocking publisher
│   ├── config/               # env loading and validation, one struct per binary
│   ├── email/                # transactional email: embedded templates, Resend and log drivers
│   ├── httpx/                # chi router and shared middleware: request IDs, logs, rate limits
│   ├── idempotency/          # Idempotency-Key support for safe retries
│   ├── kafkax/               # Kafka client setup and the at-least-once consume loop
│   ├── logging/              # slog setup; request IDs on every line
│   ├── link/                 # the Link type and its rules: URL checks, aliases, expiry
│   ├── outbox/               # outbox cleanup and Debezium status
│   ├── purge/                # removes a changed link from Redis, memory and the CDN
│   ├── redirect/             # the read path: cache layers, singleflight, GET /{code}
│   ├── redisx/               # Redis Cluster client setup
│   ├── safety/               # Google Safe Browsing client and the rescan job
│   ├── shortcode/            # sequence numbers to 7-character codes, ID blocks
│   ├── store/postgres/       # primary for writes, replica for reads
│   │   ├── queries/          # hand-written SQL
│   │   └── db/               # generated by sqlc, never edited
│   └── events/               # builds event messages from domain types
│       └── v1/               # generated by buf from contracts/, never edited
├── contracts/events/v1/      # protobuf event contracts, the source of truth for consumers
├── loadtest/                 # k6 scripts and seed data (make loadtest)
├── migrations/               # SQL schema, applied with goose
├── tools/                    # buf's module file; emails/: React Email templates (make emails)
├── docs/                     # design notes
└── infra/local/              # config and scripts for docker-compose.local.yml
```

## Status

Built and tested:

- [X] Local infrastructure: replication, Redis Cluster with failover, Redpanda, Debezium, ClickHouse, Varnish edges
- [X] Short codes: Feistel permutation and base62, with fuzz tests and benchmarks
- [X] Configuration: typed, validated env loading with redacted secrets
- [X] Link rules: URL validation (including private IP and own-domain checks), custom aliases, expiry
- [X] Schema and migrations: links, outbox, Debezium publication
- [X] Postgres store: transactional outbox, typed errors, integration tests against a real replica

Next:

- [x] ID block allocator: one `nextval` per 1,000 links
- [x] `api` binary: create, read and disable links, with rate limits, idempotency keys and graceful shutdown
- [x] `worker` binary, jobs on gocron: outbox cleanup with Debezium status, expired idempotency keys
- [x] User accounts: passwordless sign-in by emailed link or code (Resend, React Email templates), Google and GitHub login (goth) and connecting them from settings, server-side sessions in Postgres (scs)
- [x] `redirect` binary: in-process LRU, Redis Cluster, Postgres replica, singleflight, k6 load test
- [ ] API keys for programs
- [x] `worker` consumer: cache purges on link changes (Redis, every redirect's memory, CDN edges), in under a second
- [x] Click events: Kafka from `redirect`, ClickHouse via `worker`, stats in the API and dashboard
- [x] URL safety: Safe Browsing check on create, daily rescans in `worker`, a blocked page and dashboard badge
- [x] Analytics filters and periods: 24 hours to all time, local time zones, comparison with the period before, filter by any dimension, QR scans counted apart
- [x] Device and country targeting: iOS, Android and per-country destinations
- [ ] Load tests, metrics and tracing

## Design notes

- [Short codes](docs/short-codes.md): how codes are made unique without collisions
- [The redirect path](docs/redirect.md): the cache layers, purging them, what happens when one fails, and load test numbers
- [URL safety](docs/safety.md): refusing and blocking phishing and malware links, and getting a Safe Browsing key
- [Analytics](docs/analytics.md): clicks from a redirect to the dashboard, unique visitors without storing IPs, the stats API's filters
- [Local development](docs/local-development.md): every service in the local stack and how to experiment with it
