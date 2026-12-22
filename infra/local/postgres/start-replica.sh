#!/bin/sh
# Starts a streaming replica. On first boot the data directory is empty,
# so copy it from the primary with pg_basebackup. -R writes standby.signal
# and primary_conninfo, which makes this server a read-only hot standby.
set -e

PGDATA=/var/lib/postgresql/data

if [ ! -s "$PGDATA/PG_VERSION" ]; then
  echo "replica: cloning from pg-primary"
  until pg_basebackup -h pg-primary -U replicator -D "$PGDATA" -R -X stream; do
    echo "replica: primary not ready, retrying in 2s"
    rm -rf "${PGDATA:?}"/*
    sleep 2
  done
  chmod 0700 "$PGDATA"
fi

exec postgres -c hot_standby=on
