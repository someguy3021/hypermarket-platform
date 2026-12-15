#!/usr/bin/env bash
# Serve the T1 tier on the GPU host: Dory1.0-4B (looped Normalized-GPT,
# NVIDIA Nemotron Labs, Nov 2026) via llama.cpp-server GGUF.
#
# Requires a llama.cpp build with looped-model support (fresh PRs — see
# OQ #14 in deploy/serve/README.md; stable releases may refuse the arch).
#
# Env:
#   T1_MODEL_PATH  path to the Dory GGUF file (required)
#   T1_PORT        listen port (default 8080)
#   T1_CTX         context size (default 8192)
set -euo pipefail

: "${T1_MODEL_PATH:?set T1_MODEL_PATH to the Dory1.0-4B GGUF path}"
PORT="${T1_PORT:-8080}"
CTX="${T1_CTX:-8192}"

exec llama-server \
  -m "${T1_MODEL_PATH}" \
  --host 0.0.0.0 --port "${PORT}" \
  -c "${CTX}" \
  --jinja # native tool-call templating
