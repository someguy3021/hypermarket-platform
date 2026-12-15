"""In-memory session store — the Python mirror of the Go MemorySessions:
one message list per session id with a sliding TTL and a history window."""

from __future__ import annotations

import threading
import time

from .contract import Message


class MemorySessions:
    def __init__(self, ttl_seconds: int = 1800, max_messages: int = 20) -> None:
        self._lock = threading.Lock()
        self._store: dict[str, tuple[list[Message], float]] = {}
        self._ttl = ttl_seconds
        self._max = max_messages

    def history(self, session_id: str) -> list[Message]:
        with self._lock:
            entry = self._store.get(session_id)
            if entry is None or time.monotonic() > entry[1]:
                return []
            return list(entry[0])

    def append(self, session_id: str, messages: list[Message]) -> None:
        with self._lock:
            now = time.monotonic()
            # Lazy janitor: stale sessions go on append, no timer goroutine.
            for key, (_, expires) in list(self._store.items()):
                if now > expires:
                    del self._store[key]
            msgs, _ = self._store.get(session_id, ([], 0.0))
            msgs = (msgs + list(messages))[-self._max:]
            self._store[session_id] = (msgs, now + self._ttl)
