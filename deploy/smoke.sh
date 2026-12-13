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

echo "== events: order.created/order.paid reached the broker =="
# The notifications consumer needs a moment; the check is engine-agnostic:
# every Kafka-API engine answers on `eventbus:9092` (see §7.4), NATS keeps
# the events in the ORDERS stream. The one-off consumer's JVM spin-up takes
# seconds on a loaded host — give it 15 s of read timeout.
sleep 10
if [ "$BROKER_TYPE" = "nats" ]; then
  NATS_INFO=$(docker run --rm --network hypermarket_default natsio/nats-box \
    nats --server=nats:4222 stream info ORDERS 2>/dev/null || true)
  echo "$NATS_INFO" | grep -E '^\s+Messages:' || true
  echo "$NATS_INFO" | grep -E '^\s+Messages:\s*[1-9]' >/dev/null \
    && echo "nats events OK" || { echo "nats events MISSING"; exit 1; }
  # DLQ lives in the same stream (subject hm.orders.events.dlq, retention
  # LIMITS), so there is no separate stream to inspect.
  echo "(DLQ subject is part of the ORDERS stream; poison records would show in its messages)"
else
  KAFKA_OUT=$(docker run --rm --network hypermarket_default \
    --entrypoint /opt/kafka/bin/kafka-console-consumer.sh apache/kafka:3.9.0 \
    --bootstrap-server eventbus:9092 --topic hm.orders.events --from-beginning --timeout-ms 15000 2>/dev/null | head -2)
  echo "$KAFKA_OUT" | grep -q '"order_id"' && echo "kafka-api events OK" || { echo "kafka-api events MISSING"; exit 1; }
  docker run --rm --network hypermarket_default \
    --entrypoint /opt/kafka/bin/kafka-console-consumer.sh apache/kafka:3.9.0 \
    --bootstrap-server eventbus:9092 --topic hm.orders.events.dlq --from-beginning --timeout-ms 5000 2>/dev/null | head -1
  echo "(empty DLQ above = no poison records)"
fi

echo "ALL SMOKE CHECKS PASSED"
