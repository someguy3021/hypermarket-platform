#!/usr/bin/env bash
# Serve the embedding tier on the GPU host: harrier-oss-v1-0.6b (Microsoft,
# Apr 2026, MIT, 1024-dim, 32k ctx) via llama.cpp-server --embeddings.
#
# Env:
#   EMBED_MODEL_PATH  path to the harrier GGUF (required)
#   EMBED_PORT        listen port (default 8002)
set -euo pipefail

: "${EMBED_MODEL_PATH:?set EMBED_MODEL_PATH to the harrier-oss-v1-0.6b GGUF path}"
PORT="${EMBED_PORT:-8002}"

exec llama-server \
  -m "${EMBED_MODEL_PATH}" \
  --host 0.0.0.0 --port "${PORT}" \
  --embeddings \
  -c 4096
