#!/usr/bin/env bash
# One-shot live verification of S4/S5 endpoints (runs inside WSL).
set -e
TOKEN=$(curl -s -X POST http://localhost:8090/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"username":"seller","password":"password123"}' \
  | python3 -c 'import sys,json;print(json.load(sys.stdin)["access_token"])')
echo "LOGIN-OK"
echo "--- seller reviews (store-wide) ---"
curl -s "http://localhost:8090/api/v1/seller/reviews?limit=3" \
  -H "Authorization: Bearer $TOKEN" | head -c 700
echo
echo "--- buyer order shipping_status (via seller orders) ---"
curl -s "http://localhost:8090/api/v1/seller/orders?limit=1" \
  -H "Authorization: Bearer $TOKEN" | head -c 700
echo
