"""Tier routing — the Python mirror of the Go router
(services/assistant/internal/usecase/assistant/router.go). Explicit choices
win; AUTO applies the consult/search markers heuristics."""

from __future__ import annotations

from .contract import Tier

CONSULT_MARKERS = (
    "подбери", "подбрать", "собери", "собрать", "сравни", "сравнить",
    "что лучше", "что посоветуешь", "посоветуй", "помоги выбрать",
    "какой выбрать", "стоит ли", "успеет ли", "подойдёт ли", "подойдет ли",
    "совместим", "потянет", "для сборки", "для игр", "для монтажа",
    "для работы", "для программирования",
)

SEARCH_MARKERS = (
    "найди", "найдите", "покажи", "покажите", "какие есть", "есть ли",
    "ищу", "в продаже", "сколько стоит", "цена на",
)


def looks_like_search(message: str) -> bool:
    lower = message.lower()
    if any(marker in lower for marker in CONSULT_MARKERS):
        return False
    return any(marker in lower for marker in SEARCH_MARKERS)


def route_tier(requested: Tier, message: str) -> tuple[Tier, str]:
    if requested is Tier.FAST:
        return Tier.FAST, "explicit"
    if requested is Tier.STANDARD:
        return Tier.STANDARD, "explicit"
    if requested is Tier.SMART:
        return Tier.SMART, "explicit"
    if looks_like_search(message):
        return Tier.FAST, "auto-search"
    return Tier.STANDARD, "auto-consult"
