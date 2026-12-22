# Tern

Tern is a URL shortener built to practise system design at scale: a CDN in front, a cached read path, one Postgres source of truth with read replicas, an outbox streamed to Kafka by Debezium, and click analytics in ClickHouse.

No service code exists yet. This repo holds the layout and the local infrastructure.

## Layout

```
tern/
├── cmd/                       # one folder per binary, each its own deployment
│   ├── api/                   # links API: create, edit, disable
│   ├── redirect/              # hot path: code → 302
│   └── worker/                # background consumers: URL scanning, cache invalidation
├── internal/                  # shared code, importable only from inside this module
│   ├── config/                # env loading and validation, one struct per binary
│   ├── link/                  # domain types and rules
│   ├── shortcode/             # base62 codes from sequence blocks
│   ├── store/postgres/        # primary for writes, replica for reads
│   ├── cache/                 # in-process LRU and Redis Cluster
│   ├── events/                # outbox and Kafka
│   └── httpx/                 # shared HTTP middleware
├── migrations/                # SQL schema migrations
├── contracts/events/          # event schemas shared by producers and consumers
├── web/                       # frontend
├── docs/                      # design notes, e.g. docs/short-codes.md
├── infra/local/               # config and scripts used by docker-compose.local.yml
└── docker-compose.local.yml   # local development infrastructure
```

## Local infrastructure

**`docker-compose.local.yml` is for local development only.** Passwords are fixed, nothing is tuned, and every store runs on one machine. Do not deploy it.

You need Docker with Compose v2. The default stack uses about 2 GB of RAM when idle, most of it ClickHouse, Debezium and Redpanda.

```bash
# start
docker compose -f docker-compose.local.yml up -d

# start with Redis replicas, to practise failover
docker compose -f docker-compose.local.yml --profile failover up -d

# status
docker compose -f docker-compose.local.yml ps

# stop, keeping data
docker compose -f docker-compose.local.yml --profile failover down

# stop and delete all local data
docker compose -f docker-compose.local.yml --profile failover down -v
```

### Configuration

Each binary reads its settings from environment variables, loaded and validated by `internal/config`. A binary only requires the variables it uses, and it refuses to start with a list of every missing or invalid one.

```bash
cp .env.example .env.local
# generate your own short code keys and paste them into TERN_SHORTCODE_KEYS
openssl rand -hex 16 | sed -E 's/(.{8})(.{8})(.{8})(.{8})/\1,\2,\3,\4/'

make run CMD=api        # loads .env.local, then runs ./cmd/api
```

`.env.local` is not committed. `.env.example` lists every variable with a comment.

### What runs

| Service                    | Port on your machine       | What it is for                                                                  |
| -------------------------- | -------------------------- | ------------------------------------------------------------------------------- |
| `pg-primary`             | 5432                       | Postgres 17. The only database that takes writes: links and the outbox          |
| `pg-replica`             | 5433                       | Streaming replica of the primary, read-only. The redirect service reads here    |
| `redis-1` to `redis-3` | 7001 to 7003               | Redis Cluster, three masters. Keys are spread across them                       |
| `redis-4` to `redis-6` | 7004 to 7006               | Only with `--profile failover`. One replica per master                        |
| `redpanda`               | 19092                      | Kafka-compatible broker. Containers use `redpanda:9092`                       |
| `redpanda-console`       | 8080                       | Web UI for topics, messages and the Debezium connector                          |
| `debezium`               | 8083                       | Kafka Connect with the Debezium Postgres connector. Streams the outbox to Kafka |
| `clickhouse`             | 8123 (HTTP), 9000 (native) | Click analytics                                                                 |
| `edge-1`, `edge-2`     | 6081, 6082                 | Varnish caches standing in for two CDN locations                                |

`redis-cluster-init` and `redis-replicas-init` are one-off jobs that form the cluster and then exit.

Default credentials are `tern` / `tern` for Postgres and ClickHouse.

### Postgres replication

The replica clones the primary with `pg_basebackup` on first start, then follows its write-ahead log. Check it:

```bash
# on the primary: the replica should show as streaming
docker compose -f docker-compose.local.yml exec pg-primary \
  psql -U tern -c "select client_addr, state from pg_stat_replication"

# on the replica: true means it is a read-only standby
docker compose -f docker-compose.local.yml exec pg-replica \
  psql -U tern -c "select pg_is_in_recovery()"
```

To see what happens to reads when the primary dies, stop it with `docker compose -f docker-compose.local.yml stop pg-primary`. The replica keeps answering reads. It is not promoted automatically.

### Redis Cluster

Three masters is the smallest cluster Redis allows. Each node announces its hostname (`redis-1` and so on) and its own port, so cluster redirects work inside Compose. To connect from your machine with a cluster-aware client, add the hostnames to `/etc/hosts`:

```
127.0.0.1 redis-1 redis-2 redis-3 redis-4 redis-5 redis-6
```

To practise failover, start with `--profile failover`, then stop a master:

```bash
docker compose -f docker-compose.local.yml stop redis-1
# after about 10 seconds its replica is a master
docker compose -f docker-compose.local.yml exec redis-2 redis-cli -p 7002 cluster nodes
```

When `redis-1` starts again it rejoins as a replica.

### Debezium and the outbox

Debezium reads committed changes from the primary's write-ahead log. With the outbox pattern, the API inserts a link and an `outbox` row in one transaction, and Debezium publishes each outbox row to Kafka, so no event is lost if a process crashes.

Once the `outbox` table exists, register the connector:

```bash
curl -X POST -H "Content-Type: application/json" \
  --data @infra/local/debezium/outbox-connector.json \
  localhost:8083/connectors
```

The connector uses Debezium's `EventRouter`, which expects the columns `id`, `aggregatetype`, `aggregateid`, `type` and `payload`, and routes each row to the topic `tern.<aggregatetype>`. The credentials in the JSON file match the defaults in `.env.example`; change both together.

### Edge caches

`edge-1` and `edge-2` forward cache misses to the redirect service on your machine at port 8081 (`host.docker.internal:8081`). Until that service runs, they answer 503.

```bash
curl -I localhost:6081/abc   # X-Edge: edge-1, X-Cache: MISS then HIT
curl -I localhost:6082/abc   # a separate cache: its own first MISS

# disabling a link means purging every edge
curl -X PURGE localhost:6081/abc
curl -X PURGE localhost:6082/abc
```

Redirects without a `Cache-Control` header are cached for 60 seconds and 404s for 10 seconds. If the backend is down, an edge serves its stale copy for up to an hour.
