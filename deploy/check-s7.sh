#!/usr/bin/env bash
# Boost keyset pagination check (S7).
set -e
CUR=$(curl -s "http://localhost:8090/api/v1/products?limit=24&boost_first=1" \
  | python3 -c 'import sys,json;print(json.load(sys.stdin)["next_cursor"])')
curl -s "http://localhost:8090/api/v1/products?limit=24&boost_first=1&cursor=$CUR" \
  | python3 -c 'import sys,json;d=json.load(sys.stdin);print("page2 items:", len(d["items"]))'
BID=$(curl -s "http://localhost:8090/api/v1/banners?limit=1" | python3 -c 'import sys,json;print(json.load(sys.stdin)["banners"][0]["id"])')
CLICKS=$(curl -s -X POST "http://localhost:8090/api/v1/banners/$BID/click" | python3 -c 'import sys,json;print(json.load(sys.stdin)["clicks"])')
echo "banner clicks after one CTA: $CLICKS"
