#!/bin/sh
# One-shot job: joins redis-1..3 into a cluster of three masters.
# Safe to run again.
set -e

NODES="redis-1:7001 redis-2:7002 redis-3:7003"

for n in $NODES; do
  until redis-cli -h "${n%:*}" -p "${n#*:}" ping >/dev/null 2>&1; do sleep 1; done
done

if redis-cli -h redis-1 -p 7001 cluster info | grep -q "cluster_state:ok"; then
  echo "redis cluster already up"
  exit 0
fi

redis-cli --cluster create $NODES --cluster-replicas 0 --cluster-yes
