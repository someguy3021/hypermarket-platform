import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from assistant_py.router import route_tier  # noqa: E402
from assistant_py.contract import Tier  # noqa: E402


def test_explicit_tiers_win():
    assert route_tier(Tier.FAST, "подбери ПК") == (Tier.FAST, "explicit")
    assert route_tier(Tier.STANDARD, "коврики") == (Tier.STANDARD, "explicit")
    assert route_tier(Tier.SMART, "коврики") == (Tier.SMART, "explicit")


def test_auto_heuristics():
    assert route_tier(Tier.AUTO, "какие есть в продаже коврики")[0] is Tier.FAST
    assert route_tier(Tier.AUTO, "найди видеокарту")[0] is Tier.FAST
    assert route_tier(Tier.AUTO, "подбери мне части для ПК")[0] is Tier.STANDARD
    assert route_tier(Tier.AUTO, "что лучше из этих двух видеокарт")[0] is Tier.STANDARD
