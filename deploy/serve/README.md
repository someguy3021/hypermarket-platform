# Self-hosted model serving (roadmap stage E2.2)

The inference gateway routes aliases (`hm.t1`, `hm.t2`, `hm.embed`, `hm.judge`)
to OpenAI-compatible upstreams. The default posture is **self-hosted serving on
a GPU host** — a plain machine with a llama.cpp/vLLM install, reachable from the
platform's docker network by URL. Serving runs **outside** the profile cluster
(roadmap: nano/edge have no GPU budget); without it every alias answers 503 and
the assistant degrades to T0.

## Scripts

| Script | Serves | Engine |
|---|---|---|
| `serve-t1.sh` | T1 tier: Dory1.0-4B (looped, Nov 2026) | llama.cpp-server (GGUF) |
| `serve-t2.sh` | T2 tier: Qwen4-35B-A3B (open-weight MoE, Dec 2026) | vLLM (FP8) |
| `serve-embed.sh` | embeddings: harrier-oss-v1-0.6b (MIT, Apr 2026) | llama.cpp-server `--embeddings` |
| `probe-t1-dory.sh` | OQ #14 probe: structured output + latency vs loop depth | curl |
| `embed_eval.py` | OQ #13 probe: RU retrieval mini-eval of 3 embedders | python3 |

Each script takes its model path/id via env (`T1_MODEL_PATH`, `T2_MODEL_ID`,
`EMBED_MODEL_PATH`) and prints the URL it serves on. Ports: T1 :8080,
T2 :8001, embed :8002 — set `HM_T1_URL` / `HM_T2_URL` / `HM_EMBED_URL` in the
platform env-file to point the gateway at them.

## OQ #14 — Dory runtime gate (run BEFORE wiring T1)

Dory1.0-4B needs llama.cpp/vLLM builds from fresh PRs (early support). The
probe checks, on the GPU host:

1. structured output (`response_format: json_schema`) — the T1 extraction
   contract depends on it;
2. tool-call parsing sanity;
3. latency at loop depths {1, 4, max} — pick the T1 operating point.

**Verdict pass** → `hm.t1` stays Dory. **Fail** → set
`INFERENCE_ALIASES` `hm.t1.model` to `Qwen3.5-9B` GGUF (dense, Feb 2026,
smartest sub-10B per Artificial Analysis) — a config-only rollback; the code
does not change.

## OQ #13 — embedder RU check (run during E1 wiring)

`embed_eval.py` scores harrier-oss-v1-0.6b vs Qwen3-Embedding-0.6B vs BGE-M3
on the platform's own RU query↔product pairs (recall@1 / recall@3). The
winner becomes the default `hm.embed` model. All three are 1024-dim, so the
pgvector column needs no migration either way.

## Costs and posture

- No keys required: cluster-internal serving has `api_key_env` empty.
- API fallback (OpenRouter/ProxyApi) is optional and configured as
  `fallback_upstream` on `hm.t2` only — the smart tier is the only one worth
  paying for on failure.
