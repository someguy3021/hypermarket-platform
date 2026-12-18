#!/usr/bin/env bash
set -e
SID="e2e-probe-1"
echo "--- seed ---"
curl -s -X POST http://localhost:8090/api/v1/cart/items \
  -H "Content-Type: application/json" -H "X-Session-Id: $SID" \
  -d '{"sku":"HM-BK-001","quantity":1}' | head -c 300
echo
echo "--- cart read ---"
curl -s "http://localhost:8090/api/v1/cart" -H "X-Session-Id: $SID" | head -c 400
echo
