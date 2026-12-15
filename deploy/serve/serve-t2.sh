#!/usr/bin/env bash
# Serve the T2 tier on the GPU host: Qwen4-35B-A3B (open-weight MoE, ~3.8B
# active, Apache 2.0, Dec 2026) via vLLM. FP8 checkpoint fits a single
# 48 GB GPU; use the GGUF through llama.cpp on smaller cards.
#
# Env:
#   T2_MODEL_ID    HF id or local path (default Qwen/Qwen4-35B-A3B-FP8)
#   T2_PORT        listen port (default 8001)
set -euo pipefail

: "${T2_MODEL_ID:=Qwen/Qwen4-35B-A3B-FP8}"
PORT="${T2_PORT:-8001}"

exec vllm serve "${T2_MODEL_ID}" \
  --host 0.0.0.0 --port "${PORT}" \
  --enable-auto-tool-choice
