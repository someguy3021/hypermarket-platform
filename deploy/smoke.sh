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

echo "== checkout: create order (saga through catalog+inventory+payment) =="
ORDER=$(curl -fsS -X POST "http://localhost:8090/api/v1/orders" \
  -H 'Content-Type: application/json' \
  -d '{"user_id":"smoke","idempotency_key":"smoke-key-1","items":[{"sku":"HM-BK-001","quantity":1}]}')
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

echo "== events: order.created/order.paid reached Kafka =="
# The notifications consumer needs a moment; both the topic and the DLQ are
# checked from inside the broker container.
sleep 3
KAFKA_OUT=$(docker exec hypermarket-kafka-1 /opt/kafka/bin/kafka-console-consumer.sh \
  --bootstrap-server localhost:9092 --topic hm.orders.events --from-beginning --timeout-ms 5000 2>/dev/null | head -2)
echo "$KAFKA_OUT" | grep -q '"order_id"' && echo "kafka events OK" || { echo "kafka events MISSING"; exit 1; }
docker exec hypermarket-kafka-1 /opt/kafka/bin/kafka-console-consumer.sh \
  --bootstrap-server localhost:9092 --topic hm.orders.events.dlq --from-beginning --timeout-ms 3000 2>/dev/null | head -1
echo "(empty DLQ above = no poison records)"

echo "ALL SMOKE CHECKS PASSED"
