#!/bin/sh
# Registers the Debezium outbox connector (infra/local/debezium/
# outbox-connector.json) if it isn't registered yet, so link events reach
# Kafka without a manual step. Safe to run again. make dev runs it before
# the worker starts.
#
# It waits for the outbox table: the connector relies on the publication
# migration 00002 creates. Run `make migrate-up` once on a fresh database.
set -eu

connect=${DEBEZIUM_URL:-http://localhost:8083}
compose="docker compose -f docker-compose.local.yml"
config=infra/local/debezium/outbox-connector.json
timeout=${WAIT_TIMEOUT:-180}

waited=0
until curl -fsS "$connect/connectors" >/dev/null 2>&1; do
  [ "$waited" -ge "$timeout" ] && { echo "register-debezium: Kafka Connect not up after ${timeout}s" >&2; exit 1; }
  sleep 1; waited=$((waited + 1))
done

if [ "$(curl -s -o /dev/null -w '%{http_code}' "$connect/connectors/tern-outbox")" = 200 ]; then
  exit 0
fi

table=$($compose exec -T pg-primary sh -c \
  'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -Atc "select to_regclass('"'"'public.outbox'"'"') is not null"')
if [ "$table" != t ]; then
  echo "register-debezium: no outbox table yet; run make migrate-up, then restart the worker" >&2
  exit 1
fi

curl -fsS -X POST -H "Content-Type: application/json" --data @"$config" "$connect/connectors" >/dev/null
echo "register-debezium: connector tern-outbox registered"
