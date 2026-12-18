#!/usr/bin/env bash
# Live verification of the S6 finance endpoints (runs inside WSL).
set -e
TOKEN=$(curl -s -X POST http://localhost:8090/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"username":"seller","password":"password123"}' \
  | python3 -c 'import sys,json;print(json.load(sys.stdin)["access_token"])')
echo "LOGIN-OK"
echo "--- finance JSON (page 1) ---"
curl -s "http://localhost:8090/api/v1/seller/finance?limit=3" \
  -H "Authorization: Bearer $TOKEN" | head -c 900
echo
echo "--- finance CSV (first 5 lines) ---"
curl -s "http://localhost:8090/api/v1/seller/finance.csv" \
  -H "Authorization: Bearer $TOKEN" | head -5
