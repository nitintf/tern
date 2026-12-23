#!/bin/sh
# Blocks until the local containers the Go services need are ready, so
# `make dev` can start everything at once: mprocs.yml's infra process
# brings the containers up while the services wait here.
#
#   scripts/wait-for-infra.sh pg-primary redis-cluster-init redpanda
#
# A service with a healthcheck must report healthy. One without (a
# one-shot init job like redis-cluster-init) must have exited with 0.
set -eu

compose="docker compose -f docker-compose.local.yml"
timeout=${WAIT_TIMEOUT:-180}

for svc in "$@"; do
  waited=0
  while :; do
    health=$($compose ps -a --format '{{.Health}}' "$svc" 2>/dev/null || true)
    state=$($compose ps -a --format '{{.State}} {{.ExitCode}}' "$svc" 2>/dev/null || true)
    if [ "$health" = "healthy" ] || [ "$state" = "exited 0" ]; then
      break
    fi
    case $state in
      exited\ [1-9]*) echo "wait-for-infra: $svc exited with an error ($state)" >&2; exit 1 ;;
    esac
    if [ "$waited" -ge "$timeout" ]; then
      echo "wait-for-infra: gave up on $svc after ${timeout}s" >&2
      exit 1
    fi
    sleep 1
    waited=$((waited + 1))
  done
done
