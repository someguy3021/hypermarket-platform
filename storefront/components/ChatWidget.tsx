"use client";

/**
 * ChatWidget — the storefront's AI-consultant surface (roadmap stage E4).
 * Talks to the gateway's SSE endpoint POST /api/v1/assistant/chat; events
 * arrive one-to-one from the assistant service (tier notice, text deltas,
 * tool traces, product cards, done/error). The tier switcher caps how much
 * brain power a turn may spend: «быстро» = поиск без модели, «умно» = LLM-тир.
 */

import { useEffect, useRef, useState } from "react";
import type { Product } from "@/lib/api";
import { formatPrice } from "@/lib/money";

type ChatEvent = {
  kind: string;
  tier_resolved?: string;
  tier_reason?: string;
  degraded?: boolean;
  text?: string;
  tool?: string;
  tool_summary?: string;
  cards?: Product[];
  usage_tokens?: number;
  latency_ms?: number;
  err_code?: string;
  err_text?: string;
};

type ChatMessage =
  | { role: "user"; text: string }
  | { role: "assistant"; text: string; degraded?: boolean }
  | { role: "tool"; tool: string; summary: string }
  | { role: "cards"; cards: Product[] };

type TierChoice = "auto" | "fast" | "standard";

const TIER_LABELS: Record<TierChoice, string> = {
  auto: "Авто",
  fast: "Быстро",
  standard: "Умно",
};

function newSessionId(): string {
  if (typeof crypto !== "undefined" && "randomUUID" in crypto) {
    return crypto.randomUUID();
  }
  return `s-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;
}

export function ChatWidget() {
  const [open, setOpen] = useState(false);
  const [tier, setTier] = useState<TierChoice>("auto");
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [input, setInput] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const sessionRef = useRef<string>(newSessionId());
  const scrollRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    scrollRef.current?.scrollTo({ top: scrollRef.current.scrollHeight });
  }, [messages, busy]);

  async function send() {
    const text = input.trim();
    if (!text || busy) {
      return;
    }
    setInput("");
    setError(null);
    setBusy(true);
    setMessages((m) => [...m, { role: "user", text }]);

    try {
      const res = await fetch("/api/v1/assistant/chat", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          session_id: sessionRef.current,
          message: text,
          tier: tier === "auto" ? "" : tier,
        }),
      });
      if (!res.ok || !res.body) {
        throw new Error(`gateway responded ${res.status}`);
      }

      // SSE over fetch: EventSource cannot POST, so the stream is parsed
      // manually from the ReadableStream.
      const reader = res.body.getReader();
      const decoder = new TextDecoder();
      let buffer = "";

      const handleEvent = (ev: ChatEvent) => {
        if (ev.kind === "delta" && ev.text) {
          setMessages((m) => {
            const last = m[m.length - 1];
            if (last && last.role === "assistant") {
              return [
                ...m.slice(0, -1),
                { ...last, text: last.text + (ev.text ?? "") },
              ];
            }
            return [...m, { role: "assistant", text: ev.text ?? "" }];
          });
        } else if (ev.kind === "tool_started" || ev.kind === "tool_finished") {
          setMessages((m) => [
            ...m,
            { role: "tool", tool: ev.tool ?? "", summary: ev.tool_summary ?? "" },
          ]);
        } else if (ev.kind === "cards" && ev.cards?.length) {
          setMessages((m) => [...m, { role: "cards", cards: ev.cards ?? [] }]);
        } else if (ev.kind === "tier" && ev.degraded) {
          setMessages((m) => [
            ...m,
            { role: "assistant", text: "Модель временно недоступна — отвечаю поиском по каталогу.", degraded: true },
          ]);
        } else if (ev.kind === "error") {
          setError(ev.err_text || "Что-то пошло не так");
        }
      };

      // Frames are separated by a blank line; each carries `event:` + `data:`.
      for (;;) {
        const { done, value } = await reader.read();
        if (done) {
          break;
        }
        buffer += decoder.decode(value, { stream: true });
        let sep = buffer.indexOf("\n\n");
        while (sep !== -1) {
          const frame = buffer.slice(0, sep);
          buffer = buffer.slice(sep + 2);
          sep = buffer.indexOf("\n\n");
          const lines = frame.split("\n");
          const eventLine = lines.find((l) => l.startsWith("event: "));
          const dataLine = lines.find((l) => l.startsWith("data: "));
          if (!dataLine) {
            continue;
          }
          try {
            const parsed = JSON.parse(dataLine.slice(6)) as ChatEvent;
            if (eventLine) {
              parsed.kind = eventLine.slice(7).trim();
            }
            handleEvent(parsed);
          } catch {
            // Skip malformed frames; the stream continues.
          }
        }
      }
    } catch {
      setError("Не удалось связаться с ассистентом. Проверьте соединение.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      {/* Floating launcher */}
      <button
        type="button"
        onClick={() => setOpen((o) => !o)}
        aria-label={open ? "Закрыть чат с ассистентом" : "Открыть чат с ассистентом"}
        className="fixed bottom-5 right-5 z-50 flex h-14 w-14 items-center justify-center rounded-full bg-[#005bff] text-2xl text-white shadow-lg transition hover:scale-105 hover:shadow-xl"
      >
        {open ? "✕" : "💬"}
      </button>

      {open ? (
        <section
          aria-label="Чат с ассистентом"
          className="fixed bottom-24 right-5 z-50 flex h-[560px] w-[min(400px,calc(100vw-2.5rem))] flex-col overflow-hidden rounded-2xl bg-white shadow-2xl ring-1 ring-slate-200"
        >
          <header className="flex items-center gap-2 bg-[#005bff] px-4 py-3 text-white">
            <div className="flex-1">
              <p className="text-sm font-bold">Ассистент Hypermarket</p>
              <p className="text-xs text-white/70">Подберёт товар и ответит на вопросы</p>
            </div>
            <select
              aria-label="Режим ассистента"
              value={tier}
              onChange={(e) => setTier(e.target.value as TierChoice)}
              className="rounded-lg bg-white/15 px-2 py-1 text-xs outline-none"
            >
              {(Object.keys(TIER_LABELS) as TierChoice[]).map((t) => (
                <option key={t} value={t} className="text-slate-800">
                  {TIER_LABELS[t]}
                </option>
              ))}
            </select>
          </header>

          <div ref={scrollRef} className="flex-1 space-y-2 overflow-y-auto bg-slate-50 p-3">
            {messages.length === 0 ? (
              <div className="space-y-1 rounded-xl bg-white p-3 text-sm text-slate-500 ring-1 ring-slate-100">
                <p className="font-medium text-slate-700">Здравствуйте! 👋</p>
                <p>Спросите, например: «какие есть в продаже коврики для ванны» или «подбери мне части для ПК».</p>
              </div>
            ) : (
              messages.map((m, i) => {
                if (m.role === "user") {
                  return (
                    <div key={i} className="flex justify-end">
                      <p className="max-w-[85%] whitespace-pre-wrap rounded-2xl rounded-br-sm bg-[#005bff] px-3 py-2 text-sm text-white">
                        {m.text}
                      </p>
                    </div>
                  );
                }
                if (m.role === "tool") {
                  return (
                    <p key={i} className="text-center text-[11px] text-slate-400">
                      🔧 {m.tool}: {m.summary}
                    </p>
                  );
                }
                if (m.role === "cards") {
                  return (
                    <div key={i} className="grid grid-cols-2 gap-2">
                      {m.cards.slice(0, 6).map((p) => (
                        <div key={p.id} className="rounded-xl bg-white p-2 ring-1 ring-slate-100">
                          <p className="line-clamp-2 text-xs font-medium text-slate-800">{p.title}</p>
                          <p className="mt-1 text-sm font-bold text-slate-900">{formatPrice(p.price)}</p>
                          <p className="text-[10px] text-slate-400">{p.brand}</p>
                        </div>
                      ))}
                    </div>
                  );
                }
                return (
                  <div key={i} className="flex justify-start">
                    <p
                      className={`max-w-[85%] whitespace-pre-wrap rounded-2xl rounded-bl-sm px-3 py-2 text-sm ring-1 ${
                        m.degraded
                          ? "bg-amber-50 text-amber-900 ring-amber-200"
                          : "bg-white text-slate-800 ring-slate-100"
                      }`}
                    >
                      {m.text}
                    </p>
                  </div>
                );
              })
            )}
            {busy ? (
              <p className="animate-pulse text-center text-xs text-slate-400">Ассистент печатает…</p>
            ) : null}
          </div>

          {error ? (
            <p className="bg-[#f91155]/10 px-3 py-2 text-xs text-[#f91155]">{error}</p>
          ) : null}

          <div className="flex gap-2 border-t border-slate-100 p-3">
            <input
              value={input}
              onChange={(e) => setInput(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter" && !e.shiftKey) {
                  e.preventDefault();
                  void send();
                }
              }}
              placeholder="Спросите что-нибудь…"
              className="flex-1 rounded-xl bg-slate-100 px-3 py-2 text-sm outline-none placeholder:text-slate-400 focus:ring-2 focus:ring-[#005bff]/40"
            />
            <button
              type="button"
              onClick={() => void send()}
              disabled={busy || !input.trim()}
              className="rounded-xl bg-[#005bff] px-4 py-2 text-sm font-medium text-white transition hover:bg-[#0049cc] disabled:opacity-40"
            >
              ➤
            </button>
          </div>
        </section>
      ) : null}
    </>
  );
}
