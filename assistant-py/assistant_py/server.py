"""Command assistant-py: the hm.assistant.v1 gRPC surface of the LangGraph
brain. Run: python -m assistant_py.server  (gRPC :50062, see README).

The servicer streams ChatResponse events 1:1 with the Go adapter; the brain
runs on a worker thread and events travel through a queue, so the client
receives them incrementally."""

from __future__ import annotations

import logging
import os
import queue
import threading
from concurrent import futures

import grpc

from .brain import Brain
from .contract import (
    EventKind,
    Tier,
    assistant_pb2,
    assistant_pb2_grpc,
    catalog_pb2,
    catalog_pb2_grpc,
    cart_pb2_grpc,
    inventory_pb2,
    inventory_pb2_grpc,
)
from .sessions import MemorySessions
from .tools import ToolBox

_DONE = object()

logging.basicConfig(level=os.getenv("LOG_LEVEL", "INFO").upper(),
                    format="%(asctime)s %(levelname)s %(message)s")
log = logging.getLogger("assistant-py")


def _env(name: str, default: str) -> str:
    return os.getenv(name, default) or default


# --- downstream gRPC adapters ---------------------------------------------


class CatalogAdapter:
    """search/get/categories over hm.catalog.v1, returning plain dicts
    (the validator fixture's product shape)."""

    def __init__(self, addr: str, timeout: float = 3.0) -> None:
        self.channel = grpc.insecure_channel(addr)
        self.stub = catalog_pb2_grpc.CatalogServiceStub(self.channel)
        self.timeout = timeout

    def search(self, query: str, category_id: str, limit: int = 8) -> tuple[list[dict], int]:
        resp = self.stub.SearchProducts(catalog_pb2.SearchProductsRequest(
            query=query, category_id=category_id, page_size=limit,
        ), timeout=self.timeout)
        return [self._to_product(p) for p in resp.products], resp.total

    def get(self, product_id: str) -> dict | None:
        try:
            resp = self.stub.GetProduct(catalog_pb2.GetProductRequest(id=product_id), timeout=self.timeout)
        except grpc.RpcError as exc:
            if exc.code() == grpc.StatusCode.NOT_FOUND:
                return None
            raise
        return self._to_product(resp.product)

    def categories(self) -> list[dict]:
        resp = self.stub.ListCategories(catalog_pb2.ListCategoriesRequest(), timeout=self.timeout)
        return [self._to_category(c) for c in resp.categories]

    @staticmethod
    def _to_product(p) -> dict:
        return {
            "id": p.id, "sku": p.sku, "title": p.title, "description": p.description,
            "brand": p.brand, "category": p.category,
            "price_minor": p.price.minor_units, "currency": p.price.currency_code,
            "image_url": p.image_url,
            "attributes": {
                key: {"kind": _attr_kind(v), "string": v.string_value,
                      "number": v.number_value, "bool": v.bool_value}
                for key, v in p.attributes.items()
            },
        }

    @staticmethod
    def _to_category(c) -> dict:
        return {"id": c.id, "parent_id": c.parent_id, "slug": c.slug, "title": c.title,
                "children": [CatalogAdapter._to_category(child) for child in c.children]}


def _attr_kind(v) -> str:
    which = v.WhichOneof("value")
    if which == "number_value":
        return "number"
    if which == "bool_value":
        return "bool"
    return "string"


class InventoryAdapter:
    def __init__(self, addr: str, timeout: float = 3.0) -> None:
        self.channel = grpc.insecure_channel(addr)
        self.stub = inventory_pb2_grpc.InventoryServiceStub(self.channel)
        self.timeout = timeout

    def stock(self, sku: str) -> tuple[int | None, bool]:
        try:
            resp = self.stub.GetStock(inventory_pb2.GetStockRequest(sku=sku), timeout=self.timeout)
        except grpc.RpcError as exc:
            if exc.code() == grpc.StatusCode.NOT_FOUND:
                return None, False
            raise
        if resp.stock is None:
            return None, False
        return resp.stock.available, True


class CartAdapter:
    def __init__(self, addr: str, timeout: float = 3.0) -> None:
        self.channel = grpc.insecure_channel(addr)
        self.stub = cart_pb2_grpc.CartServiceStub(self.channel)
        self.timeout = timeout

    def add_item(self, session_id: str, sku: str, quantity: int) -> None:
        self.stub.AddItem(cart_pb2.AddItemRequest(session_id=session_id, sku=sku, quantity=quantity),
                          timeout=self.timeout)


# --- servicer ---------------------------------------------------------------


def _tier_from_proto(tier: int) -> str:
    """proto enum → the wire string the brain's Tier.parse understands."""
    return Tier.parse(assistant_pb2.Tier.Name(tier).removeprefix("TIER_").lower()).value


class AssistantServicer(assistant_pb2_grpc.AssistantServiceServicer):
    def __init__(self, brain: Brain) -> None:
        self.brain = brain
        self.log = logging.getLogger("assistant-py.chat")

    def Chat(self, request, context):
        events: queue.Queue = queue.Queue()

        def emit(event) -> None:
            events.put(event)

        def run() -> None:
            try:
                self.brain.chat(request.session_id, request.message,
                                _tier_from_proto(request.tier), emit)
            except Exception as exc:  # noqa: BLE001 — the stream must close cleanly
                self.log.exception("chat turn failed")
                events.put(_make_error("internal", "assistant failure"))
            finally:
                events.put(_DONE)

        threading.Thread(target=run, daemon=True).start()
        while True:
            event = events.get()
            if event is _DONE:
                break
            yield _to_proto_event(event)


def _make_error(code: str, text: str):
    return assistant_pb2.ChatResponse(error=assistant_pb2.ErrorEvent(code=code, message=text))


def _to_proto_event(event):
    kind = event.kind
    if kind is EventKind.TIER_NOTICE:
        return assistant_pb2.ChatResponse(tier_notice=assistant_pb2.TierNotice(
            resolved=_tier_value(event.tier_resolved),
            reason=event.tier_reason,
            degraded=event.degraded,
        ))
    if kind is EventKind.TEXT_DELTA:
        return assistant_pb2.ChatResponse(text_delta=assistant_pb2.TextDelta(text=event.text))
    if kind is EventKind.TOOL_STARTED:
        return assistant_pb2.ChatResponse(tool_started=assistant_pb2.ToolTrace(
            tool=event.tool, summary=event.tool_summary))
    if kind is EventKind.TOOL_FINISHED:
        return assistant_pb2.ChatResponse(tool_finished=assistant_pb2.ToolTrace(
            tool=event.tool, summary=event.tool_summary))
    if kind is EventKind.PRODUCT_CARDS:
        cards = [_to_proto_product(p) for p in event.cards]
        return assistant_pb2.ChatResponse(product_cards=assistant_pb2.ProductCards(products=cards))
    if kind is EventKind.DONE:
        usage = event.usage
        return assistant_pb2.ChatResponse(done=assistant_pb2.Done(
            resolved=_tier_value(event.tier_resolved),
            usage=assistant_pb2.Usage(
                input_tokens=usage.input_tokens if usage else 0,
                output_tokens=usage.output_tokens if usage else 0,
                total_tokens=usage.total_tokens if usage else 0,
            ),
            latency_ms=event.latency_ms,
        ))
    return assistant_pb2.ChatResponse(error=assistant_pb2.ErrorEvent(
        code=event.err_code, message=event.err_text))


def _tier_value(value: str):
    tiers = {
        "fast": assistant_pb2.Tier.TIER_FAST,
        "standard": assistant_pb2.Tier.TIER_STANDARD,
        "smart": assistant_pb2.Tier.TIER_SMART,
    }
    return tiers.get(value, assistant_pb2.Tier.TIER_AUTO)


def _to_proto_product(p: dict):
    attrs = {}
    for key, v in (p.get("attributes") or {}).items():
        kind = v.get("kind")
        if kind == "number":
            attrs[key] = catalog_pb2.AttributeValue(number_value=v.get("number", 0))
        elif kind == "bool":
            attrs[key] = catalog_pb2.AttributeValue(bool_value=v.get("bool", False))
        else:
            attrs[key] = catalog_pb2.AttributeValue(string_value=v.get("string", ""))
    return catalog_pb2.Product(
        id=p["id"], sku=p["sku"], title=p["title"], description=p.get("description", ""),
        brand=p.get("brand", ""), category=p.get("category", ""),
        price=catalog_pb2.Money(minor_units=p.get("price_minor", 0),
                                currency_code=p.get("currency", "RUB")),
        image_url=p.get("image_url", ""),
        attributes=attrs,
    )


def main() -> None:
    addr = _env("GRPC_ADDR", ":50062")
    inference_url = _env("INFERENCE_URL", "http://localhost:8091")
    enable_cart = _env("ENABLE_CART_TOOL", "1") in ("1", "true", "yes")
    max_rounds = int(_env("MAX_AGENT_ROUNDS", "6"))

    toolbox = ToolBox(
        catalog=CatalogAdapter(_env("CATALOG_ADDR", "localhost:50051")),
        inventory=InventoryAdapter(_env("INVENTORY_ADDR", "localhost:50052")),
        cart=CartAdapter(_env("CART_ADDR", "localhost:50055")) if enable_cart else None,
        enable_cart_tool=enable_cart,
    )
    brain = Brain(toolbox, MemorySessions(), inference_url,
                  enable_cart_tool=enable_cart, max_agent_rounds=max_rounds)

    server = grpc.server(futures.ThreadPoolExecutor(max_workers=8))
    assistant_pb2_grpc.add_AssistantServiceServicer_to_server(AssistantServicer(brain), server)
    server.add_insecure_port(addr)
    server.start()
    log.info("assistant-py serving on %s (inference=%s, cart_tool=%s)", addr, inference_url, enable_cart)
    server.wait_for_termination()


if __name__ == "__main__":
    main()
