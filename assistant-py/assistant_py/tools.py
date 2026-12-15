"""Tool dispatch — the Python mirror of the Go tools.go: the model reaches
only these scoped catalog/inventory/cart operations, results come back as
LLM-facing digests plus UI-facing product cards."""

from __future__ import annotations

import json

from .contract import ToolCall
from .validator import BuildIssue, render_report, validate_pc_build

TOOL_SEARCH_PRODUCTS = "search_products"
TOOL_GET_PRODUCT = "get_product"
TOOL_CHECK_STOCK = "check_stock"
TOOL_VALIDATE_PC_BUILD = "validate_pc_build"
TOOL_ADD_TO_CART = "add_to_cart"


class ToolBox:
    """gRPC-backed tools; one instance per service, shared across turns."""

    def __init__(self, catalog, inventory, cart, enable_cart_tool: bool) -> None:
        self.catalog = catalog
        self.inventory = inventory
        self.cart = cart
        self.enable_cart_tool = enable_cart_tool
        self._categories = None  # lazy tree cache

    def specs(self, tier: str) -> list[dict]:
        """OpenAI-format tool schemas for the tier (T2 = agentic surface)."""
        specs = [
            {
                "type": "function",
                "function": {
                    "name": TOOL_SEARCH_PRODUCTS,
                    "description": "Поиск товаров по каталогу. Возвращает до N товаров с ценой и характеристиками.",
                    "parameters": {
                        "type": "object",
                        "properties": {
                            "query": {"type": "string", "description": "Поисковый запрос на русском языке"},
                            "category": {"type": "string", "description": "Подсказка категории (например: коврики для ванной, процессоры)"},
                        },
                        "required": ["query"],
                    },
                },
            },
            {
                "type": "function",
                "function": {
                    "name": TOOL_GET_PRODUCT,
                    "description": "Полная карточка одного товара по id.",
                    "parameters": {
                        "type": "object",
                        "properties": {"product_id": {"type": "string"}},
                        "required": ["product_id"],
                    },
                },
            },
            {
                "type": "function",
                "function": {
                    "name": TOOL_CHECK_STOCK,
                    "description": "Доступный остаток товара на складе по sku.",
                    "parameters": {
                        "type": "object",
                        "properties": {"sku": {"type": "string"}},
                        "required": ["sku"],
                    },
                },
            },
        ]
        if tier == "smart":
            specs.append({
                "type": "function",
                "function": {
                    "name": TOOL_VALIDATE_PC_BUILD,
                    "description": "Проверка совместимости подобранных компонентов ПК (детерминированные правила: сокеты, "
                                   "тип памяти, мощность БП, длины и форм-факторы). Сначала найди компоненты search_products, "
                                   "затем передай их sku по ролям сюда. Отсутствующую роль просто опусти — она будет помечена.",
                    "parameters": {
                        "type": "object",
                        "properties": {
                            "cpu": {"type": "string", "description": "sku процессора"},
                            "motherboard": {"type": "string", "description": "sku материнской платы"},
                            "ram": {"type": "string", "description": "sku оперативной памяти"},
                            "gpu": {"type": "string", "description": "sku видеокарты"},
                            "psu": {"type": "string", "description": "sku блока питания"},
                            "ssd": {"type": "string", "description": "sku накопителя"},
                            "case": {"type": "string", "description": "sku корпуса"},
                        },
                    },
                },
            })
            if self.enable_cart_tool:
                specs.append({
                    "type": "function",
                    "function": {
                        "name": TOOL_ADD_TO_CART,
                        "description": "Добавить товар в корзину пользователя (sku из search_products/get_product).",
                        "parameters": {
                            "type": "object",
                            "properties": {
                                "sku": {"type": "string"},
                                "quantity": {"type": "number", "description": "Количество, по умолчанию 1"},
                            },
                            "required": ["sku"],
                        },
                    },
                })
        return specs

    def exec(self, call: ToolCall, session_id: str) -> tuple[str, list[dict]]:
        """Dispatch one tool call → (LLM digest, UI cards). Unknown tools and
        malformed arguments return an error digest, never raise."""
        try:
            if call.name == TOOL_SEARCH_PRODUCTS:
                return self._search(call.arguments)
            if call.name == TOOL_GET_PRODUCT:
                return self._get_product(call.arguments)
            if call.name == TOOL_CHECK_STOCK:
                return self._check_stock(call.arguments)
            if call.name == TOOL_VALIDATE_PC_BUILD:
                return self._validate_build(call.arguments)
            if call.name == TOOL_ADD_TO_CART:
                return self._add_to_cart(call.arguments, session_id)
            return _error_digest(f"unknown tool {call.name}"), []
        except json.JSONDecodeError as exc:
            return _error_digest(f"bad arguments: {exc}"), []

    # --- implementations -----------------------------------------------------

    def _search(self, args_json: str) -> tuple[str, list[dict]]:
        args = json.loads(args_json or "{}")
        query = str(args.get("query", ""))
        category_id = ""
        if args.get("category"):
            category_id = self.resolve_category_hint(str(args["category"]))
        items, total = self.catalog.search(query, category_id, limit=8)
        return _search_digest(query, items, total), items

    def _get_product(self, args_json: str) -> tuple[str, list[dict]]:
        args = json.loads(args_json or "{}")
        product = self.catalog.get(str(args.get("product_id", "")))
        if product is None:
            return '{"error":"product not found"}', []
        stock, _ = self.inventory.stock(product["sku"])
        stock_line = "остаток неизвестен"
        if stock is not None:
            stock_line = f"доступно на складе: {stock}"
        digest = json.dumps({
            "id": product["id"], "sku": product["sku"], "title": product["title"],
            "price_minor": product["price_minor"], "brand": product["brand"],
            "category": product["category"],
            "attributes": {k: v.get(v.get("kind") or "string", "") for k, v in product.get("attributes", {}).items()},
            "stock": stock_line,
        }, ensure_ascii=False)
        return digest, [product]

    def _check_stock(self, args_json: str) -> tuple[str, list[dict]]:
        args = json.loads(args_json or "{}")
        sku = str(args.get("sku", ""))
        stock, known = self.inventory.stock(sku)
        if not known:
            return json.dumps({"sku": sku, "available": None}), []
        return json.dumps({"sku": sku, "available": stock}), []

    def _validate_build(self, args_json: str) -> tuple[str, list[dict]]:
        args = json.loads(args_json or "{}")
        parts: dict[str, dict] = {}
        not_found: list[str] = []
        for role, sku in args.items():
            if not str(sku).strip():
                continue
            product = self.catalog.get(str(sku))
            if product is None:
                not_found.append(f"{ROLE_TITLES.get(role, role)}: {sku}")
                continue
            parts[role] = product

        report = validate_pc_build(parts)
        for nf in sorted(not_found):
            report.issues.append(BuildIssue(kind="warning", detail=f"товар не найден в каталоге — {nf}"))
            if report.compatible:
                report.summary = "Сборка соберётся, но есть замечания."
        return json.dumps(render_report(report), ensure_ascii=False), []

    def _add_to_cart(self, args_json: str, session_id: str) -> tuple[str, list[dict]]:
        if self.cart is None:
            return '{"error":"cart tool is disabled"}', []
        args = json.loads(args_json or "{}")
        sku = str(args.get("sku", "")).strip()
        if not sku:
            raise json.JSONDecodeError("sku is required", args_json or "", 0)
        quantity = int(float(args.get("quantity", 1)))
        quantity = max(1, min(99, quantity))
        self.cart.add_item(session_id, sku, quantity)
        return json.dumps({"added": sku, "quantity": quantity}), []

    # --- helpers -------------------------------------------------------------

    def resolve_category_hint(self, hint: str) -> str:
        hint = hint.strip().lower()
        if not hint:
            return ""

        def walk(nodes: list[dict]) -> str:
            for node in nodes:
                title = node["title"].lower()
                slug = node["slug"].lower()
                if title == hint or slug == hint or hint in title:
                    return node["id"]
                found = walk(node.get("children", []))
                if found:
                    return found
            return ""

        if self._categories is None:
            self._categories = self.catalog.categories()
        return walk(self._categories)


def _error_digest(message: str) -> str:
    return json.dumps({"error": message}, ensure_ascii=False)


def _search_digest(query: str, items: list[dict], total: int) -> str:
    return json.dumps({
        "query": query,
        "total": total,
        "items": [
            {
                "id": p["id"], "sku": p["sku"], "title": p["title"],
                "price_minor": p["price_minor"], "brand": p["brand"],
                "attributes": {
                    k: v.get(v.get("kind") or "string", "") for k, v in p.get("attributes", {}).items()
                },
            }
            for p in items
        ],
    }, ensure_ascii=False)


def brief_args(args_json: str) -> str:
    return args_json[:80] + "…" if len(args_json) > 80 else args_json
