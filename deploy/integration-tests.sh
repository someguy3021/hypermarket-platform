#!/usr/bin/env bash
# Integration tests against throwaway Postgres DBs on the compose network.
# The suites self-apply the service migrations and wipe tables, so they run
# against scratch databases (ct_test / co_test / inv_test) — never the demo
# data. Coverage profiles land in deploy/covtmp/ for the workspace merge.
set -e
REPO="/mnt/d/()Store/dev/0_Personal/hypermarket-platform"
NET=hypermarket_default
OUT="$REPO/deploy/covtmp"
MODCACHE="$REPO/deploy/.gomod"
mkdir -p "$OUT" "$MODCACHE"

docker exec hypermarket-postgres-1 psql -U hm -d postgres \
  -c "DROP DATABASE IF EXISTS ct_test;" -c "CREATE DATABASE ct_test;" \
  -c "DROP DATABASE IF EXISTS co_test;" -c "CREATE DATABASE co_test;" \
  -c "DROP DATABASE IF EXISTS inv_test;" -c "CREATE DATABASE inv_test;" \
  -c "DROP DATABASE IF EXISTS rv_test;" -c "CREATE DATABASE rv_test;" \
  -c "DROP DATABASE IF EXISTS au_test;" -c "CREATE DATABASE au_test;" \
  -c "DROP DATABASE IF EXISTS ad_test;" -c "CREATE DATABASE ad_test;" \
  -c "DROP DATABASE IF EXISTS nt_test;" -c "CREATE DATABASE nt_test;" \
  -c "DROP DATABASE IF EXISTS pm_test;" -c "CREATE DATABASE pm_test;" \
  -c "DROP DATABASE IF EXISTS an_test;" -c "CREATE DATABASE an_test;" > /dev/null

run_in_golang() {
  local dir="$1" pkg="$2" dsn="$3" covname="$4"
  docker run --rm --network "$NET" \
    -v "$REPO":/src -v "$OUT":/covout -v "$MODCACHE":/gomod -w "/src/$dir" \
    -e TEST_PG_DSN="$dsn" \
    -e GOCACHE=/tmp/gocache -e GOMODCACHE=/gomod \
    -e CGO_ENABLED=0 \
    golang:1.27-alpine \
    sh -c "go test -coverprofile=/covout/$covname -coverpkg=./... $pkg" 2>&1 | tail -2
}

echo "== catalog: hybrid search integration =="
run_in_golang "services/catalog" "./internal/adapter/secondary/postgres/ -run TestIntegration" \
  "postgres://hm:hm-dev-password@postgres:5432/ct_test?sslmode=disable" catalog-int.out

echo "== reviews: reviews/votes/replies/Q&A integration =="
run_in_golang "services/reviews" "./internal/adapter/secondary/postgres/ -run TestIntegration" \
  "postgres://hm:hm-dev-password@postgres:5432/rv_test?sslmode=disable" reviews-int.out

echo "== checkout: orders/outbox integration =="
run_in_golang "services/checkout" "./internal/adapter/secondary/postgres/ -run TestIntegration" \
  "postgres://hm:hm-dev-password@postgres:5432/co_test?sslmode=disable" checkout-int.out

echo "== inventory: apply migrations to scratch DB =="
docker run --rm --network "$NET" \
  -v "$REPO":/src -w "/src/services/inventory" \
  -e PG_DSN="postgres://hm:hm-dev-password@postgres:5432/inv_test?sslmode=disable" \
  -e GOCACHE=/tmp/gocache -e GOMODCACHE=/gomod -e CGO_ENABLED=0 \
  golang:1.27-alpine sh -c "go run ./cmd/inventory migrate up" 2>&1 | tail -1

echo "== inventory: oversell race integration =="
run_in_golang "services/inventory" "./internal/adapter/secondary/postgres/ -run TestIntegration" \
  "postgres://hm:hm-dev-password@postgres:5432/inv_test?sslmode=disable" inventory-int.out

# ---- stage 2: the previously zero-coverage adapters (T2 tails) ------------
# Each suite self-applies its migrations, so a fresh scratch DB is enough.

echo "== auth: users/refresh tokens integration =="
run_in_golang "services/auth" "./internal/adapter/secondary/postgres/ -run TestIntegration" \
  "postgres://hm:hm-dev-password@postgres:5432/au_test?sslmode=disable" auth-int.out

echo "== admin: campaigns integration =="
run_in_golang "services/admin" "./internal/adapter/secondary/postgres/ -run TestIntegration" \
  "postgres://hm:hm-dev-password@postgres:5432/ad_test?sslmode=disable" admin-int.out

echo "== notifications: feed integration =="
run_in_golang "services/notifications" "./internal/adapter/secondary/postgres/ -run TestIntegration" \
  "postgres://hm:hm-dev-password@postgres:5432/nt_test?sslmode=disable" notifications-int.out

echo "== payments: payments/webhook deliveries integration =="
run_in_golang "services/payments" "./internal/adapter/secondary/postgres/ -run TestIntegration" \
  "postgres://hm:hm-dev-password@postgres:5432/pm_test?sslmode=disable" payments-int.out

echo "== analytics: ingest/totals integration =="
run_in_golang "services/analytics" "./internal/adapter/secondary/postgres/ -run TestIntegration" \
  "postgres://hm:hm-dev-password@postgres:5432/an_test?sslmode=disable" analytics-int.out

echo "INTEGRATION-DONE (profiles in deploy/covtmp/)"
