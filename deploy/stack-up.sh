#!/usr/bin/env bash
# Robust everyday stack bring-up. Runs INSIDE WSL in a single wsl.exe session
# (one distro boot, no per-command round trips that race the cold boot).
#
# Why it exists: after Windows reboot / VM idle kill, systemd boots the
# distro slowly, dockerd lags in "activating", and postgres may spend
# minutes in crash recovery (unclean kill) — while every PG-dependent
# service crash-loops until it turns healthy. Plain `compose up` against
# that state fails or half-works. This script waits through each stage.
#
# Usage (from Windows): make stack-up [ENV=.env] [BUILD=1]
# Usage (from WSL):     bash deploy/stack-up.sh [ENV_FILE] [--build]
set -euo pipefail

cd "$(dirname "$0")/.." # repo root

ENV_FILE="${1:-.env}"
shift || true
BUILD_FLAG=""
for arg in "$@"; do
  [ "$arg" = "--build" ] && BUILD_FLAG="--build"
done

COMPOSE="docker compose -f deploy/docker-compose.yml --env-file $ENV_FILE"

echo "[stack-up] waiting for the docker engine (cold VM: systemd may still be activating it)..."
for i in $(seq 1 60); do
  if docker info >/dev/null 2>&1; then
    break
  fi
  [ "$i" = 60 ] && { echo "[stack-up] docker engine not ready after 5 min — abort"; exit 1; }
  sleep 5
done
echo "[stack-up] docker engine ready"

# Postgres first: compose's own dependency wait gives up on an unhealthy
# postgres far sooner than crash recovery can take, failing `up -d` before
# our tolerant wait below ever runs. So: postgres alone -> wait healthy ->
# then the rest (dependencies are already satisfied).
$COMPOSE up -d postgres

echo "[stack-up] waiting for postgres healthy (crash recovery after an unclean kill can take minutes)..."
for i in $(seq 1 120); do
  pg_id=$($COMPOSE ps -q postgres 2>/dev/null || true)
  st=$([ -n "$pg_id" ] && docker inspect -f '{{.State.Health.Status}}' "$pg_id" 2>/dev/null || echo missing)
  [ "$st" = "healthy" ] && break
  [ "$i" = 120 ] && { echo "[stack-up] postgres not healthy after 10 min — see: docker logs hypermarket-postgres-1"; exit 1; }
  sleep 5
done
echo "[stack-up] postgres healthy"

# PG-dependent services crash-loop until postgres accepts connections;
# give their restart policies a moment to settle, then report.
sleep 10
$COMPOSE ps --format '{{.Name}}\t{{.Status}}'
echo "[stack-up] done — storefront :3000, gateway :8090 (verify: make smoke)"
