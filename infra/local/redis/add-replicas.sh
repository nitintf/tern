#!/bin/sh
# One-shot job for the failover profile: adds redis-4..6 as replicas.
# redis-cli gives each new replica to the master with the fewest,
# so each of the three masters ends up with one. Safe to run again.
set -e

for n in redis-4:7004 redis-5:7005 redis-6:7006; do
  host=${n%:*}; port=${n#*:}
  until redis-cli -h "$host" -p "$port" ping >/dev/null 2>&1; do sleep 1; done

  if redis-cli -h "$host" -p "$port" cluster info | grep -q "cluster_known_nodes:1"; then
    redis-cli --cluster add-node "$n" redis-1:7001 --cluster-slave
    # Let the new replica join before the next one picks a master.
    sleep 3
  else
    echo "$n already in the cluster"
  fi
done
