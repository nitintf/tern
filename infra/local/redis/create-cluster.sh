#!/bin/sh
# One-shot job, run on every `docker compose up`: joins redis-1..3 into a
# cluster of three masters, or repairs the cluster after a restart.
# Safe to run again.
#
# Why repairs: nodes find each other by IP, saved in nodes.conf in their
# volumes. `make down` removes the network, so on the next `up` the
# containers get new IPs while nodes.conf still lists the old ones, and
# the cluster stays down. CLUSTER MEET at the current IPs fixes that: a
# node that hears from a known node ID at a new address updates it.
set -e

NODES="redis-1:7001 redis-2:7002 redis-3:7003"
# Replicas from --profile failover, when they are running.
EXTRA="redis-4:7004 redis-5:7005 redis-6:7006"

for n in $NODES; do
  until redis-cli -h "${n%:*}" -p "${n#*:}" ping >/dev/null 2>&1; do sleep 1; done
done

state() { redis-cli -h redis-1 -p 7001 cluster info | grep -q "cluster_state:ok"; }
# Healthy: the state is ok and every node is reachable. "ok" alone is
# not enough: right after a restart a node reports ok from its saved
# config until the node timeout (5s) shows the others are unreachable.
healthy() { state && ! redis-cli -h redis-1 -p 7001 cluster nodes | grep -qE "fail|disconnected"; }

known=$(redis-cli -h redis-1 -p 7001 cluster info | sed -n 's/^cluster_known_nodes:\([0-9]*\).*/\1/p')
if [ "${known:-1}" -le 1 ]; then
  redis-cli --cluster create $NODES --cluster-replicas 0 --cluster-yes
  exit 0
fi

# Introduce every node to every other at its current address. Harmless
# when the addresses haven't changed.
all=""
for n in $NODES $EXTRA; do
  ip=$(getent hosts "${n%:*}" | awk '{print $1}')
  [ -n "$ip" ] && all="$all $ip:${n#*:}"
done
for a in $all; do
  for b in $all; do
    [ "$a" = "$b" ] && continue
    redis-cli -h "${a%:*}" -p "${a#*:}" cluster meet "${b%:*}" "${b#*:}" >/dev/null
  done
done

i=0
until healthy; do
  i=$((i + 1))
  if [ "$i" -gt 30 ]; then
    echo "redis cluster still down after 30s" >&2
    redis-cli -h redis-1 -p 7001 cluster nodes >&2
    exit 1
  fi
  sleep 1
done
echo "redis cluster up"
