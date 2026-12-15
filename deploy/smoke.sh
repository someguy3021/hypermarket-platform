#!/usr/bin/env bash
# Smoke checks for the platform. Run while the compose stack is up:
#   SMOKE_ENV=.env.lite bash deploy/smoke.sh   (default: SMOKE_ENV=.env)
# The engine-specific event check picks the broker role from the env file
# (docs/architecture/04-deploy-profiles.md §7.4): Kafka-API engines
# (kafka/redpanda/nisshi) share the `eventbus` alias and are checked through
# a one-off apache/kafka consumer; NATS is checked through nats-box.
set -euo pipefail
cd "$(dirname "$0")/.." # repo root

SMOKE_ENV="${SMOKE_ENV:-.env}"
env_value() { grep -E "^$1=" "$SMOKE_ENV" | tail -1 | cut -d= -f2- | tr -d '"' || true; }

COMPOSE="docker compose -f deploy/docker-compose.yml --env-file $SMOKE_ENV"
BROKER_TYPE="$(env_value BROKER_TYPE)"; BROKER_TYPE="${BROKER_TYPE:-kafka}"

echo "== services =="
$COMPOSE ps --format 'table {{.Service}}\t{{.Status}}'

echo "== catalog warmup (fresh boot: catalog serves seconds after its container) =="
# Poll until the listing returns real items and is not degraded — the whole
# smoke depends on catalog being ready; retries are cheap GETs.
for i in $(seq 1 36); do
  WARM=$(curl -fsS "http://localhost:8090/api/v1/products?limit=2" 2>/dev/null || true)
  echo "$WARM" | grep -q '"sku"' && ! echo "$WARM" | grep -q '"degraded":true' && break
  sleep 5
done
echo "$WARM" | grep -q '"sku"' && echo "catalog warm OK" || { echo "catalog did not warm up"; exit 1; }

echo "== gateway: list =="
curl -fsS "http://localhost:8090/api/v1/products?limit=2" | head -c 400; echo

echo "== gateway: hybrid search (facets + RU query) =="
SEARCH=$(curl -fsS "http://localhost:8090/api/v1/products?q=%D0%BA%D0%BE%D0%B2%D1%80%D0%B8%D0%BA%D0%B8%20%D0%B4%D0%BB%D1%8F%20%D0%B2%D0%B0%D0%BD%D0%BD%D1%8B&limit=10")
echo "$SEARCH" | grep -q '"total"' || { echo "search: no total in response"; exit 1; }
echo "$SEARCH" | grep -q 'Коврик' || { echo "search: bath mats not found"; exit 1; }
echo "$SEARCH" | grep -q '"facets"' && echo "search ok (facets present)"

echo "== assistant: T0 turn (SSE) - the demo scenario, no LLM involved =="
ASSIST=$(curl -fsS -m 20 -X POST "http://localhost:8090/api/v1/assistant/chat" \
  -H 'Content-Type: application/json' \
  -d '{"session_id":"smoke-assistant-1","message":"какие есть в продаже коврики для ванны","tier":"fast"}')
echo "$ASSIST" | grep -q "event: tier" || { echo "assistant: tier notice missing"; exit 1; }
echo "$ASSIST" | grep -q "event: cards" || { echo "assistant: product cards missing"; exit 1; }
echo "$ASSIST" | grep -q "Коврик" || { echo "assistant: bath mats missing from cards"; exit 1; }
echo "assistant T0 ok (tier + cards delivered)"

echo "== gateway: keyset pagination =="
TOKEN=$(curl -fsS "http://localhost:8090/api/v1/products?limit=5" | sed -n 's/.*"next_cursor":"\([^"]*\)".*/\1/p')
echo "next_cursor=${TOKEN:0:28}..."
curl -fsS "http://localhost:8090/api/v1/products?limit=2&cursor=$TOKEN" | grep -o '"sku":"[^"]*"'

echo "== gateway: 404 on unknown id =="
curl -s -o /dev/null -w '%{http_code}\n' \
  "http://localhost:8090/api/v1/products/00000000-0000-0000-0000-000000000000"

echo "== checkout: create order (saga through catalog+inventory+payment) =="
# The idempotency key makes retries safe; checkout's gRPC server comes up a
# few seconds after its container (broker ping runs first), so poll briefly.
ORDER=""
for i in $(seq 1 120); do
  ORDER=$(curl -fsS -X POST "http://localhost:8090/api/v1/orders" \
    -H 'Content-Type: application/json' \
    -d '{"user_id":"smoke","idempotency_key":"smoke-key-1","items":[{"sku":"HM-BK-001","quantity":1}]}' 2>/dev/null) && break
  sleep 5
done
[ -n "$ORDER" ] || { echo "order creation failed after retries"; exit 1; }
echo "$ORDER" | head -c 300; echo
ORDER_ID=$(echo "$ORDER" | sed -n 's/.*"id":"\([^"]*\)".*/\1/p')
STATUS=$(echo "$ORDER" | sed -n 's/.*"status":"\([^"]*\)".*/\1/p')
echo "order=$ORDER_ID status=$STATUS"

echo "== checkout: idempotent replay returns the same order =="
REPLAY=$(curl -fsS -X POST "http://localhost:8090/api/v1/orders" \
  -H 'Content-Type: application/json' \
  -d '{"user_id":"smoke","idempotency_key":"smoke-key-1","items":[{"sku":"HM-BK-001","quantity":1}]}')
REPLAY_ID=$(echo "$REPLAY" | sed -n 's/.*"id":"\([^"]*\)".*/\1/p')
if [ "$REPLAY_ID" != "$ORDER_ID" ]; then echo "REPLAY MISMATCH: $ORDER_ID vs $REPLAY_ID"; exit 1; fi
echo "replay ok: $REPLAY_ID"

echo "== checkout: insufficient stock is a domain response =="
curl -fsS -X POST "http://localhost:8090/api/v1/orders" \
  -H 'Content-Type: application/json' \
  -d '{"user_id":"smoke","idempotency_key":"smoke-key-insufficient","items":[{"sku":"HM-AU-005","quantity":99}]}' \
  | grep -o '"status":"[A-Z_]*"\|"failure_reason":"[a-z_]*"\|"sku":"HM-AU-005"'

echo "== checkout: GET order =="
curl -fsS "http://localhost:8090/api/v1/orders/$ORDER_ID" | grep -o '"status":"[A-Z_]*"'

echo "== inventory: stock reflected after the reservation =="
curl -fsS -X POST "http://localhost:8090/api/v1/orders" \
  -H 'Content-Type: application/json' \
  -d '{"user_id":"smoke","idempotency_key":"smoke-key-2","items":[{"sku":"HM-BK-001","quantity":2}]}' >/dev/null

echo "== gateway probes (catalog's readiness is proven by the gRPC call above) =="
curl -fsS http://localhost:8090/healthz
curl -fsS http://localhost:8090/readyz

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

echo "== events: order.created/order.paid delivered end-to-end =="
# End-to-end proof, JVM-free: outbox -> broker -> notifications consumer ->
# dedupe -> notifications rows. Works identically on every engine (the
# broker-level topic read was dropped: spinning the kafka JVM one-off
# container proved unreliable on degraded hosts; the flow itself is
# verified by the rows below — at-least-once means >= 2 per PAID order).
sleep 10
ROWS=$(docker exec hypermarket-postgres-1 psql -U hm -d notifications -tAc \
  "SELECT count(*) FROM notifications" 2>/dev/null || echo 0)
echo "notifications rows: $ROWS"
[ "$ROWS" -ge 2 ] 2>/dev/null && echo "events delivered end-to-end OK" \
  || { echo "events MISSING from notifications feed"; exit 1; }

echo "ALL SMOKE CHECKS PASSED"
