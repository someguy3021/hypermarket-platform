"""Brain tests on a fake LLM (no network): T0 templates, T1 tool pass,
T2 validator round, cart tool, degradation. The graph is driven end-to-end
through Brain.chat exactly like the servicer drives it, and the tool
dispatch runs the REAL ToolBox over fake gRPC adapters."""

import json
import sys
from pathlib import Path

import pytest
from langchain_core.messages import AIMessage

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from assistant_py.brain import Brain  # noqa: E402
from assistant_py.sessions import MemorySessions  # noqa: E402
from assistant_py.tools import ToolBox  # noqa: E402
from assistant_py.contract import EventKind  # noqa: E402


# --- fake downstream adapters (same interface as the server's) --------------

class FakeCatalog:
    def __init__(self, search_items=None, product=None):
        self.search_items = search_items or []
        self.search_total = len(self.search_items)
        self.product = product
        self._tree = [{"id": "c-bath", "slug": "bath-mats",
                       "title": "Коврики для ванной", "children": []}]

    def search(self, query, category_id, limit=8):
        return self.search_items, self.search_total

    def get(self, product_id):
        return self.product

    def categories(self):
        return self._tree


class FakeInventory:
    def stock(self, sku):
        return 7, True


class FakeCart:
    def __init__(self):
        self.writes = []

    def add_item(self, session_id, sku, quantity):
        self.writes.append((session_id, sku, quantity))


# --- fake LLM ---------------------------------------------------------------

class FakeLLM:
    """Scripted ChatOpenAI stand-in: invoke #1 → pass1, #2+ → pass2."""

    def __init__(self, pass1, pass2=None):
        self.pass1 = pass1
        self.pass2 = pass2
        self.calls = 0
        self.fail = False

    def invoke(self, messages):
        self.calls += 1
        if self.fail:
            raise RuntimeError("inference down")
        return self.pass1 if self.calls == 1 else self.pass2

    def bind_tools(self, tools):
        return self


# --- harness ------------------------------------------------------------------

DEMO_PRODUCT = {
    "id": "p1", "sku": "HM-CPU-001", "title": "Процессор Astral R7",
    "description": "", "brand": "Astral", "category": "Комплектующие ПК",
    "price_minor": 2799000, "currency": "RUB", "image_url": "",
    "attributes": {
        "socket": {"kind": "string", "string": "AM5"},
        "tdp_w": {"kind": "number", "number": 105},
    },
}

BATH_MAT = {
    "id": "p2", "sku": "HM-BM-001", "title": "Коврик для ванной AquaStep 50x80",
    "description": "", "brand": "AquaStep", "category": "Товары для ванной",
    "price_minor": 69000, "currency": "RUB", "image_url": "", "attributes": {},
}


class Collector:
    def __init__(self):
        self.events = []

    def emit(self, event):
        self.events.append(event)

    def kinds(self):
        return {e.kind for e in self.events}

    def text(self):
        return "".join(e.text for e in self.events if e.kind is EventKind.TEXT_DELTA)

    def cards(self):
        out = []
        for e in self.events:
            if e.kind is EventKind.PRODUCT_CARDS:
                out.extend(e.cards)
        return out


def make_brain(fake_llm, toolbox=None, **opts):
    return Brain(toolbox or ToolBox(FakeCatalog(), FakeInventory(), FakeCart(), True),
                 MemorySessions(), "http://localhost:8091", enable_cart_tool=True, **opts)


# --- tests ---------------------------------------------------------------------

def test_t0_flow_never_touches_the_model(monkeypatch):
    toolbox = ToolBox(FakeCatalog(search_items=[BATH_MAT]),
                      FakeInventory(), FakeCart(), True)
    brain = make_brain(None, toolbox)

    def explode(alias):
        raise AssertionError("T0 must not call the model")
    monkeypatch.setattr(brain, "_chat_model", explode)

    c = Collector()
    brain.chat("s", "какие есть в продаже коврики", "fast", c.emit)
    assert EventKind.PRODUCT_CARDS in c.kinds()
    assert EventKind.DONE in c.kinds()
    assert "Нашёл 1 товаров" in c.text()
    assert any("Коврик" in p["title"] for p in c.cards())


def test_t0_empty_result_template(monkeypatch):
    toolbox = ToolBox(FakeCatalog(), FakeInventory(), FakeCart(), True)
    brain = make_brain(None, toolbox)
    monkeypatch.setattr(brain, "_chat_model", lambda alias: (_ for _ in ()).throw(AssertionError("no model")))
    c = Collector()

    brain.chat("s", "квантовые диски", "fast", c.emit)
    assert "ничего не нашлось" in c.text()
    assert not c.cards()


def test_t1_tool_pass_reuses_answer(monkeypatch):
    toolbox = ToolBox(FakeCatalog(search_items=[BATH_MAT]),
                      FakeInventory(), FakeCart(), True)
    fake = FakeLLM(
        pass1=AIMessage(content="", tool_calls=[{
            "name": "search_products", "args": {"query": "коврики для ванны"}, "id": "c1",
        }], usage_metadata={"input_tokens": 100, "output_tokens": 10, "total_tokens": 110}),
        pass2=AIMessage(content="Вот подходящие коврики.",
                        usage_metadata={"input_tokens": 40, "output_tokens": 12, "total_tokens": 52}),
    )
    brain = make_brain(fake, toolbox)
    monkeypatch.setattr(brain, "_chat_model", lambda alias: fake)
    c = Collector()

    brain.chat("s", "нужен коврик в ванную", "standard", c.emit)
    assert "Вот подходящие коврики." in c.text()
    assert fake.calls == 2, "answer must be reused from the last pass (no duplicate call)"
    assert [p["sku"] for p in c.cards()] == ["HM-BM-001"], "real dispatch must surface the search cards"
    done = [e for e in c.events if e.kind is EventKind.DONE][0]
    assert done.usage.total_tokens == 162


def test_t2_validator_round(monkeypatch):
    toolbox = ToolBox(FakeCatalog(product=DEMO_PRODUCT), FakeInventory(), FakeCart(), True)
    fake = FakeLLM(
        pass1=AIMessage(content="", tool_calls=[{
            "name": "validate_pc_build",
            "args": {"cpu": "HM-CPU-001", "motherboard": "HM-CPU-001"},
            "id": "c2",
        }]),
        pass2=AIMessage(content="Сокеты совпадают — сборка совместима."),
    )
    brain = make_brain(fake)
    monkeypatch.setattr(brain, "_chat_model", lambda alias: fake)
    c = Collector()

    brain.chat("s", "проверь сборку", "smart", c.emit)
    assert fake.calls == 2, "the loop must stop when the pass answers without tools"
    assert "совместима" in c.text()
    assert any(e.kind is EventKind.TIER_NOTICE and e.tier_resolved == "smart" for e in c.events)


def test_t2_add_to_cart_uses_chat_session(monkeypatch):
    cart = FakeCart()
    toolbox = ToolBox(FakeCatalog(), FakeInventory(), cart, True)
    fake = FakeLLM(
        pass1=AIMessage(content="", tool_calls=[{
            "name": "add_to_cart", "args": {"sku": "HM-BM-001", "quantity": 2}, "id": "c3",
        }]),
        pass2=AIMessage(content="Добавил в корзину."),
    )
    brain = make_brain(fake, toolbox)
    monkeypatch.setattr(brain, "_chat_model", lambda alias: fake)
    c = Collector()

    brain.chat("sess-9", "купи коврик", "smart", c.emit)
    assert cart.writes == [("sess-9", "HM-BM-001", 2)], "chat session id doubles as cart session"


def test_degraded_falls_back_to_t0(monkeypatch):
    toolbox = ToolBox(FakeCatalog(search_items=[BATH_MAT]),
                      FakeInventory(), FakeCart(), True)
    fake = FakeLLM(pass1=AIMessage(content="ответ"))
    fake.fail = True
    brain = make_brain(fake, toolbox)
    monkeypatch.setattr(brain, "_chat_model", lambda alias: fake)
    c = Collector()

    brain.chat("s", "подбери видеокарту", "standard", c.emit)
    degraded = [e for e in c.events if e.kind is EventKind.TIER_NOTICE and e.degraded]
    assert degraded, "degraded tier notice missing"
    assert EventKind.PRODUCT_CARDS in c.kinds(), "T0 fallback must still produce cards"
