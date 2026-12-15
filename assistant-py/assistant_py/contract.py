"""Shared shapes of the assistant brain — the Python mirror of the Go
domain (services/assistant/internal/domain/assistant). The two
implementations exchange the same contract (hm.assistant.v1) and emit the
same event stream; only the runtime differs.

Generated gRPC stubs live in assistant_py/gen (built from api/proto via
grpcio-tools, see README) and are imported lazily through the gen path.
"""

from __future__ import annotations

import os
import sys
from dataclasses import dataclass, field
from enum import Enum
from typing import Any, Callable, Optional

# Generated stubs: hm/assistant/v1/... inside assistant_py/gen.
_GEN_DIR = os.path.join(os.path.dirname(__file__), "gen")
if _GEN_DIR not in sys.path:
    sys.path.insert(0, _GEN_DIR)

from hm.assistant.v1 import assistant_pb2, assistant_pb2_grpc  # noqa: E402
from hm.catalog.v1 import catalog_pb2, catalog_pb2_grpc  # noqa: E402
from hm.cart.v1 import cart_pb2, cart_pb2_grpc  # noqa: E402
from hm.inventory.v1 import inventory_pb2, inventory_pb2_grpc  # noqa: E402

__all__ = [
    "assistant_pb2",
    "assistant_pb2_grpc",
    "catalog_pb2",
    "catalog_pb2_grpc",
    "cart_pb2",
    "cart_pb2_grpc",
    "cart_pb2_grpc",
    "inventory_pb2",
    "inventory_pb2_grpc",
    "inventory_pb2_grpc",
    "Tier",
    "Role",
    "ToolCall",
    "Message",
    "ToolSpec",
    "ChatRequest",
    "Usage",
    "ChatResponse",
    "StreamDelta",
    "Event",
    "EventKind",
    "Emitter",
]


class Tier(str, Enum):
    AUTO = "auto"
    FAST = "fast"
    STANDARD = "standard"
    SMART = "smart"

    @classmethod
    def parse(cls, raw: str) -> "Tier":
        value = (raw or "").strip().lower()
        if value in ("fast", "t0"):
            return cls.FAST
        if value in ("standard", "t1"):
            return cls.STANDARD
        if value in ("smart", "t2"):
            return cls.SMART
        return cls.AUTO


class Role(str, Enum):
    SYSTEM = "system"
    USER = "user"
    ASSISTANT = "assistant"
    TOOL = "tool"


@dataclass
class ToolCall:
    id: str
    name: str
    arguments: str  # JSON object produced by the model


@dataclass
class Message:
    role: Role
    content: str = ""
    tool_calls: list[ToolCall] = field(default_factory=list)
    tool_call_id: str = ""
    tool_name: str = ""


@dataclass
class ToolSpec:
    name: str
    description: str
    parameters: dict[str, Any]  # JSON schema object


@dataclass
class ChatRequest:
    model: str
    messages: list[Message]
    tools: list[ToolSpec] = field(default_factory=list)


@dataclass
class Usage:
    input_tokens: int = 0
    output_tokens: int = 0
    total_tokens: int = 0

    def add(self, other: "Usage") -> "Usage":
        return Usage(
            input_tokens=self.input_tokens + other.input_tokens,
            output_tokens=self.output_tokens + other.output_tokens,
            total_tokens=self.total_tokens + other.total_tokens,
        )


@dataclass
class ChatResponse:
    content: str = ""
    tool_calls: list[ToolCall] = field(default_factory=list)
    finish_reason: str = ""
    usage: Usage = field(default_factory=Usage)


@dataclass
class StreamDelta:
    content: str = ""
    finish_reason: str = ""
    usage: Optional[Usage] = None
    err: Optional[Exception] = None


class EventKind(str, Enum):
    TIER_NOTICE = "tier"
    TEXT_DELTA = "delta"
    TOOL_STARTED = "tool_started"
    TOOL_FINISHED = "tool_finished"
    PRODUCT_CARDS = "cards"
    DONE = "done"
    ERROR = "error"


@dataclass
class Event:
    kind: EventKind
    tier_resolved: str = ""
    tier_reason: str = ""
    degraded: bool = False
    text: str = ""
    tool: str = ""
    tool_summary: str = ""
    cards: list[dict] = field(default_factory=list)
    usage: Optional[Usage] = None
    latency_ms: int = 0
    err_code: str = ""
    err_text: str = ""


# Emitter consumes orchestrator events; the gRPC servicer forwards them.
Emitter = Callable[[Event], None]
