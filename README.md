<p align="center">
  <img src="docs/images/logo.png" width="88" height="88" alt="Tern logo: a T with swept wings and a forked tail">
</p>

<h1 align="center">Tern</h1>

<p align="center">
  A fast, self-hostable URL shortener with real-time analytics.
</p>

<p align="center">
  <img alt="Go" src="https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white">
  <img alt="React" src="https://img.shields.io/badge/React-19-149ECA?logo=react&logoColor=white">
  <img alt="Postgres" src="https://img.shields.io/badge/Postgres-primary%20%2B%20replica-4169E1?logo=postgresql&logoColor=white">
  <img alt="ClickHouse" src="https://img.shields.io/badge/ClickHouse-analytics-FFCC01?logo=clickhouse&logoColor=black">
  <img alt="License" src="https://img.shields.io/badge/license-MIT-e8553a">
</p>

<p align="center">
  <img src="docs/images/screenshot-analytics.png" alt="The Tern analytics dashboard: clicks over 30 days compared with the period before, and breakdowns by country and device">
</p>

---

Tern turns long URLs into short ones like `tern.li/launch-day` and redirects visitors in a few milliseconds. Most redirects are answered from a cache and never touch the database. Every click is streamed through Kafka into ClickHouse and shows up on the dashboard within seconds.

## Features

- **Short links.** Random 7-character codes that never collide, or a custom alias. Optional expiry.
- **Analytics.** Clicks and unique visitors from the last 24 hours to all time, in your time zone, compared with the period before. Break down and filter by country, city, region, continent, referrer, device, browser, OS, QR scan and destination.
- **Device and country targeting.** Send iPhone, Android or per-country visitors to their own destination.
- **QR codes.** With the Tern mark in the middle, in five colors, as PNG or SVG. Scans are counted apart from clicks.
- **Link safety.** URLs are checked against Google Safe Browsing on create and rescanned daily. A link that turns malicious is blocked within minutes.
- **Instant changes.** Disabling a link clears it from Redis, every redirect server's memory and the CDN in under a second.
- **Passwordless accounts.** Sign in with an emailed link or code, or with Google or GitHub.
- **Privacy.** Unique visitors are counted with a daily keyed hash. IP addresses are never stored.

<table>
  <tr>
    <td><img src="docs/images/screenshot-link.png" alt="A link's page: its clicks, QR code, targets and details"></td>
    <td><img src="docs/images/screenshot-create.png" alt="Creating a link: destination, short code, expiry and targeting, with a live preview"></td>
  </tr>
</table>

## Architecture

![Tern architecture: read path, write path and events](docs/images/architecture.png)

Three Go services share one module:

| Service      | Job                                                                         |
| ------------ | --------------------------------------------------------------------------- |
| `redirect` | The hot path. Resolves a code and answers `302`                           |
| `api`      | Accounts, links and stats for the dashboard                                 |
| `worker`   | Consumes events: purges caches, rescans URLs, loads clicks into ClickHouse  |

**Reads** go through four layers: the CDN, an in-process LRU on each redirect server, Redis Cluster, then a Postgres replica. Concurrent misses on one code share a single database read.

**Writes** go to the Postgres primary, together with an outbox row in the same transaction. Debezium streams the outbox to Kafka, so an event exists exactly when the change was saved. Events are Protobuf, versioned in [`contracts/events/v1`](contracts/events/v1/link.proto) and checked for breaking changes with `buf`.

**Failures stay contained.** Without the primary, existing links keep redirecting. Without Redis, redirects fall back to Postgres. Without Kafka, redirects carry on and stop recording clicks.

## Tech stack

| Layer     | Tools                                                                                      |
| --------- | ------------------------------------------------------------------------------------------ |
| Backend   | Go, chi, pgx, sqlc, goose, franz-go, gocron                                                |
| Data      | Postgres with streaming replication, Redis Cluster, Redpanda (Kafka), Debezium, ClickHouse |
| Edge      | Varnish locally, any CDN with purge in production                                          |
| Dashboard | React 19, TanStack Router and Query, Tailwind CSS 4, shadcn/ui, Recharts                   |
| Email     | Resend with React Email templates                                                          |

## Getting started

You need Go 1.27+, Node 22+ with pnpm, and Docker with Compose v2.

```bash
git clone https://github.com/nitintf/tern.git && cd tern

cp .env.example .env.local
# Generate short code keys and paste them into TERN_SHORTCODE_KEYS:
openssl rand -hex 16 | sed -E 's/(.{8})(.{8})(.{8})(.{8})/\1,\2,\3,\4/'

make up            # Postgres, Redis, Redpanda, Debezium, ClickHouse, Varnish
make migrate-up    # create the schema
make dev           # api, redirect, worker and the dashboard, in one terminal
```

The dashboard runs at `http://localhost:5173` and short links at `http://localhost:8081`. Run `make help` for every target. `make check` runs the formatter, linters and tests with the race detector.

## Documentation

- [Short codes](docs/short-codes.md): collision-free codes from a sequence and a Feistel permutation
- [The redirect path](docs/redirect.md): cache layers, purging, targeting, failure modes and load test numbers
- [Analytics](docs/analytics.md): from a click to the dashboard, and the stats API
- [URL safety](docs/safety.md): Safe Browsing checks and rescans
- [Local development](docs/local-development.md): every service in the stack and how to experiment with it

## License

[MIT](LICENSE)
