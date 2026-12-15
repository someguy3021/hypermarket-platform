#!/usr/bin/env python3
"""OQ #13 probe: RU retrieval mini-eval over the platform's own query-to-
product pairs. Compares three open embedders (all 1024-dim) served behind
the OpenAI-compatible /v1/embeddings protocol and reports recall@1/@3.

Usage (GPU host, with the models served by llama.cpp):
    BASE_URL=http://localhost:8002 python3 deploy/serve/embed_eval.py

The winner becomes the default `hm.embed` model in INFERENCE_ALIASES (config
only; the pgvector column is 1024-dim for all three, no migration needed).
"""

import json
import os
import urllib.request
from typing import Dict, List

BASE_URL = os.environ.get("BASE_URL", "http://localhost:8002")
MODELS = os.environ.get("MODELS", "hm.embed").split(",")

# Demo pairs (query, [matching product titles]). Extend with real search
# logs before drawing production conclusions — this is a smoke-grade eval.
PAIRS: List[tuple] = [
    ("коврики для ванны", [
        "Коврик для ванной AquaStep 50x80 см, серый",
        "Коврик для ванной SoftStep 60x90 см, микрофибра",
        "Коврик для ванной AquaKids 40x60 см, резина",
    ]),
    ("нескользящий коврик в душевую кабину", [
        "Коврик для ванной WoodLook 60x40 см",
        "Коврик для ванной AquaStep 50x80 см, серый",
    ]),
    ("видеокарта для 4к игр", [
        "Видеокарта Pixelforge RTX-флагман 16 ГБ",
        "Видеокарта Vertexon RX-класс 16 ГБ",
    ]),
    ("мощный процессор для сборки ПК", [
        "Процессор Nexion i7 12 ядер LGA1700",
        "Процессор Astral R7 8 ядер AM5",
    ]),
    ("быстрый ssd на 1 терабайт", [
        "Накопитель SSD Kvant M.2 1 ТБ PCIe 4.0",
        "Накопитель SSD VaultBox 2.5\" 1 ТБ SATA",
    ]),
    ("бюджетный смартфон с nfc", [
        "Смартфон Zephyr Lite 4/64 ГБ, Midnight",
        "Смартфон Pixelia 8a 128 ГБ, Porcelain",
    ]),
    ("тихие наушники для самолёта", [
        "Наушники SonicWave ANC Pro, Bluetooth 5.3",
    ]),
    ("телевизор на кухню недорого", [
        "Телевизор Visio 32\" HD",
        "Телевизор Visio 43\" Full HD Smart",
    ]),
]


def embed(model: str, texts: List[str]) -> List[List[float]]:
    body = json.dumps({"model": model, "input": texts}).encode()
    req = urllib.request.Request(
        BASE_URL + "/v1/embeddings", data=body,
        headers={"Content-Type": "application/json"})
    with urllib.request.urlopen(req, timeout=60) as resp:
        data = json.load(resp)
    out = [None] * len(texts)
    for item in data["data"]:
        out[item["index"]] = item["embedding"]
    return out


def cosine(a: List[float], b: List[float]) -> float:
    dot = sum(x * y for x, y in zip(a, b))
    na = sum(x * x for x in a) ** 0.5
    nb = sum(x * x for x in b) ** 0.5
    return dot / (na * nb or 1.0)


def eval_model(model: str) -> Dict[str, float]:
    hits1 = hits3 = total = 0
    for query, positives in PAIRS:
        titles = [t for _, pos in PAIRS for t in pos]
        qvec = embed(model, [query])[0]
        tvecs = embed(model, titles)
        scored = sorted(
            zip(titles, tvecs),
            key=lambda tt: cosine(qvec, tt[1]), reverse=True)
        top = [t for t, _ in scored[:3]]
        total += 1
        if top[0] in positives:
            hits1 += 1
        if any(t in positives for t in top):
            hits3 += 1
    return {"recall@1": hits1 / total, "recall@3": hits3 / total}


def main() -> None:
    print(f"base_url={BASE_URL}")
    for model in MODELS:
        try:
            scores = eval_model(model)
            print(f"{model}: recall@1={scores['recall@1']:.2f} "
                  f"recall@3={scores['recall@3']:.2f}")
        except Exception as exc:  # noqa: BLE001 — probe prints and continues
            print(f"{model}: FAILED ({exc})")


if __name__ == "__main__":
    main()
