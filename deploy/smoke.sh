#!/usr/bin/env bash
# Smoke checks for the stage-1 stack. Run while the compose stack is up:
#   bash deploy/smoke.sh
set -euo pipefail
cd "$(dirname "$0")/.." # repo root

COMPOSE="docker compose -f deploy/docker-compose.yml --env-file .env"

echo "== services =="
$COMPOSE ps --format 'table {{.Service}}\t{{.Status}}'

echo "== gateway: list =="
curl -fsS "http://localhost:8090/api/v1/products?limit=2" | head -c 400; echo

echo "== gateway: keyset pagination =="
TOKEN=$(curl -fsS "http://localhost:8090/api/v1/products?limit=5" | sed -n 's/.*"next_cursor":"\([^"]*\)".*/\1/p')
echo "next_cursor=${TOKEN:0:28}..."
curl -fsS "http://localhost:8090/api/v1/products?limit=2&cursor=$TOKEN" | grep -o '"sku":"[^"]*"'

echo "== gateway: 404 on unknown id =="
curl -s -o /dev/null -w '%{http_code}\n' \
  "http://localhost:8090/api/v1/products/00000000-0000-0000-0000-000000000000"

echo "== probes (inside the compose network) =="
docker run --rm --network hypermarket_default curlimages/curl:8 -fsS http://catalog:8081/readyz
docker run --rm --network hypermarket_default curlimages/curl:8 -fsS http://gateway:8080/healthz

echo "== degradation demo: kill catalog, gateway must degrade, not fail =="
$COMPOSE stop catalog >/dev/null
sleep 1
curl -fsS -D - -o /dev/null "http://localhost:8090/api/v1/products" | grep -iE '^HTTP|^X-Degraded'
curl -fsS "http://localhost:8090/api/v1/products" | grep -o '"degraded":[a-z]*'
$COMPOSE start catalog >/dev/null
sleep 4
echo "-- catalog back:"
curl -fsS "http://localhost:8090/api/v1/products?limit=1" | grep -o '"degraded":[a-z]*'

echo "== storefront SSR =="
curl -fsS http://localhost:3000 | grep -o '<title>[^<]*</title>'

echo "ALL SMOKE CHECKS PASSED"
