#!/usr/bin/env bash
# Live e2e: seller advances a line -> buyer order detail reflects it.
set -e
GATEWAY=http://localhost:8090
SELLER=$(curl -s -X POST $GATEWAY/api/v1/auth/login -H "Content-Type: application/json" \
  -d '{"username":"seller","password":"password123"}' \
  | python3 -c 'import sys,json;print(json.load(sys.stdin)["access_token"])')
BUYER=$(curl -s -X POST $GATEWAY/api/v1/auth/login -H "Content-Type: application/json" \
  -d '{"username":"demo","password":"password123"}' \
  | python3 -c 'import sys,json;print(json.load(sys.stdin)["access_token"])')
ORDER=21f98222-3e33-4c9f-a2fe-7c36d4ba5d85

echo "--- seller: advance HM-BM-001 -> collecting ---"
curl -s -X POST "$GATEWAY/api/v1/seller/orders/$ORDER/lines/HM-BM-001/shipping" \
  -H "Authorization: Bearer $SELLER" -H "Content-Type: application/json" \
  -d '{"status":"collected"}' | head -c 300
echo
echo "--- buyer: order detail items ---"
curl -s "$GATEWAY/api/v1/orders/$ORDER" -H "Authorization: Bearer $BUYER" \
  | python3 -c 'import sys,json;o=json.load(sys.stdin);print([(i["sku"],i.get("shipping_status")) for i in o["items"]])'
