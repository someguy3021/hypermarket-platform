#!/usr/bin/env bash
# Coverage sweep runner: per-module unit profiles + integration profiles
# (deploy/covtmp/ if present) merged WITHOUT duplicate blocks.
#
# The repo host runs make targets through WSL/Windows interchangeably, so
# this script is the single canonical merge entry (make coverage calls it).
#
# Usage: deploy/coverage.sh [OUT=coverage.out]
set -e
cd "$(dirname "$0")/.."

OUT="${1:-coverage.out}"
GO="${GO:-go}"

rm -f "$OUT" deploy/covtmp/*.out 2>/dev/null || true

echo "== unit sweep: per-module profiles =="
for m in api pkg services/*/; do
  (cd "$m" && "$GO" test -coverprofile=_cov.out -coverpkg=./... ./... > /dev/null 2>&1)
  if [ -f "$m/_cov.out" ]; then
    echo "$m/_cov.out"
  fi
done > /tmp/hm_profiles.txt

ARGS=""
while read -r p; do
  [ -f "$p" ] && ARGS="$ARGS $p"
done < /tmp/hm_profiles.txt

echo "== integration profiles (deploy/integration-tests.sh) =="
bash deploy/integration-tests.sh > /dev/null 2>&1 || echo "integration suites failed — merging unit profiles only"
for p in deploy/covtmp/*.out; do
  [ -f "$p" ] && ARGS="$ARGS $p"
done

echo "== merge =="
# Merge needs a python: prefer explicit PY, then python3 (Linux/WSL), then
# python (Windows shells) — the same sweep runs on both hosts interchangeably.
PY="${PY:-}"
if [ -z "$PY" ]; then
  if command -v python3 >/dev/null 2>&1; then PY=python3; else PY=python; fi
fi
"$PY" deploy/merge-coverage.py "$OUT" $ARGS
rm -f services/*/_cov.out pkg/_cov.out api/_cov.out
echo "coverage: $OUT"
