# Local development

Everything here describes `docker-compose.local.yml`. **It is for local development only.** Passwords are fixed, nothing is tuned, and every store runs on one machine. Do not deploy it.

## What runs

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

## Postgres replication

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

## Redis Cluster

Three masters is the smallest cluster Redis allows. Each node announces its hostname (`redis-1` and so on) and its own port, so cluster redirects work inside Compose. Your machine can't resolve those names, but every node publishes its own port on localhost, so the Go services set `TERN_REDIS_DIAL_HOST=127.0.0.1`: they dial each node at that host, keeping its port. Another cluster-aware client on your machine needs the names in `/etc/hosts` instead:

```
127.0.0.1 redis-1 redis-2 redis-3 redis-4 redis-5 redis-6
```

To see what the redirect service caches, `redis-cli -c -p 7001 get tern:link:v1:<code>` (inside any node's container).

To practise failover, start with `--profile failover`, then stop a master:

```bash
docker compose -f docker-compose.local.yml stop redis-1
# after about 10 seconds its replica is a master
docker compose -f docker-compose.local.yml exec redis-2 redis-cli -p 7002 cluster nodes
```

When `redis-1` starts again it rejoins as a replica.

`make down` removes the Docker network, so the next `make up` gives every node a new IP while their saved cluster config (`nodes.conf`, in the volumes) still lists the old ones. The `redis-cluster-init` job notices the cluster is down and introduces the nodes to each other again at their new addresses.

## Debezium and the outbox

Debezium reads committed changes from the primary's write-ahead log. With the outbox pattern, the API inserts a link and an `outbox` row in one transaction, and Debezium publishes each outbox row to Kafka, so no event is lost if a process crashes.

`make dev` registers the connector before the worker starts (`scripts/register-debezium.sh`, also `make debezium`). It needs the `outbox` table, so run `make migrate-up` once on a fresh database.

Each message's key is the link's code, its value is a protobuf `events.v1.LinkEvent`, and an `eventType` header names the event. To read one:

```bash
docker compose -f docker-compose.local.yml exec redpanda \
  rpk topic consume tern.link -n 1 -f '%v{hex}\n' | xxd -r -p > event.binpb
go tool -modfile=tools/buf.mod buf convert contracts --type events.v1.LinkEvent \
  --from event.binpb#format=binpb --to -#format=json
```

The connector uses Debezium's `EventRouter`, which expects the columns `id`, `aggregatetype`, `aggregateid`, `type` and `payload`, and routes each row to the topic `tern.<aggregatetype>`. The credentials in the JSON file match the defaults in `.env.example`; change both together.

The worker deletes outbox rows after `TERN_OUTBOX_RETENTION` and logs Debezium's status each time. A warning that Debezium "is not connected" means events are piling up unpublished.

**Rolling back `00002_create_outbox.sql` while Debezium runs breaks its slot.** The rollback drops `dbz_publication`. Postgres then cannot decode the WAL written before the publication was recreated, and Debezium retries forever with `publication "dbz_publication" does not exist`. To recover locally, drop the slot and register the connector again. Events written in between are lost.

```bash
curl -X DELETE localhost:8083/connectors/tern-outbox
docker compose -f docker-compose.local.yml exec pg-primary \
  psql -U tern -c "select pg_drop_replication_slot('debezium')"
curl -X POST -H "Content-Type: application/json" \
  --data @infra/local/debezium/outbox-connector.json localhost:8083/connectors
```

## Edge caches

`edge-1` and `edge-2` forward cache misses to the redirect service on your machine at port 8081 (`host.docker.internal:8081`). Until that service runs, they answer 503.

```bash
curl -I localhost:6081/abc   # X-Edge: edge-1, X-Cache: MISS then HIT
curl -I localhost:6082/abc   # a separate cache: its own first MISS

# disabling a link means purging every edge
curl -X PURGE localhost:6081/abc
curl -X PURGE localhost:6082/abc
```

The redirect service sends `Cache-Control` itself: 60 seconds for a redirect (less when the link expires sooner), 10 seconds for a 404. Responses without the header fall back to the same times. If the backend is down, an edge serves its stale copy for up to an hour.
