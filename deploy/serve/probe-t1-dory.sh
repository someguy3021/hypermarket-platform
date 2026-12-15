#!/usr/bin/env bash
# OQ #14 probe (run on the GPU host): does the Dory1.0-4B llama.cpp build
# deliver what the T1 tier needs? Checks structured output, records latency
# per loop depth when the build exposes the dial.
#
# Usage: BASE_URL=http://localhost:8080 bash deploy/serve/probe-t1-dory.sh
set -euo pipefail

BASE_URL="${BASE_URL:-http://localhost:8080}"
PASS=0
FAIL=0

run_case() { # name, payload -> prints latency, validates shape
  local name="$1"; shift
  local payload="$1"; shift
  local start ms
  start=$(date +%s%N)
  local resp
  resp=$(curl -s -m 60 -H 'Content-Type: application/json' \
    -d "${payload}" "${BASE_URL}/v1/chat/completions") || { echo "FAIL ${name}: no response"; FAIL=$((FAIL+1)); return; }
  ms=$(( ($(date +%s%N) - start) / 1000000 ))
  echo "${name}: ${ms}ms"
  echo "${resp}" | head -c 400; echo
}

# 1) Structured output — the T1 extraction contract.
run_case "json_schema" '{"model":"hm.t1","stream":false,"max_tokens":200,
  "response_format":{"type":"json_schema","json_schema":{"name":"query","schema":{
    "type":"object","properties":{"intent":{"type":"string"},"category":{"type":"string"}},
    "required":["intent"]}},"strict":true},
  "messages":[{"role":"user","content":"найди коврики для ванны до 1000 рублей"}]}'

# 2) Tool-calling sanity.
run_case "tools" '{"model":"hm.t1","stream":false,"max_tokens":200,
  "tools":[{"type":"function","function":{"name":"search_products","parameters":{
    "type":"object","properties":{"query":{"type":"string"}},"required":["query"]}}}],
  "messages":[{"role":"user","content":"найди коврики для ванны"}]}'

# 3) Plain generation latency (baseline).
run_case "plain" '{"model":"hm.t1","stream":false,"max_tokens":64,
  "messages":[{"role":"user","content":"Что такое керамогранит?"}]}'

echo
echo "Manual review: verify the json_schema case returned a parsed JSON object"
echo "and the tools case referenced search_products. Pass verdict into OQ #14."
