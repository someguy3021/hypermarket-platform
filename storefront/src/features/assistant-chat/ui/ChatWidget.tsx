"use client";

/**
 * ChatWidget — the storefront's AI-consultant surface (roadmap stage E4).
 * Talks to the gateway's SSE endpoint POST /api/v1/assistant/chat; events
 * arrive one-to-one from the assistant service (tier notice, text deltas,
 * tool traces, product cards, done/error). The tier switcher caps how much
 * brain power a turn may spend: «быстро» = поиск без модели, «умно» = LLM-тир.
 */

import Box from "@mui/material/Box";
import Fab from "@mui/material/Fab";
import IconButton from "@mui/material/IconButton";
import Paper from "@mui/material/Paper";
import Select from "@mui/material/Select";
import TextField from "@mui/material/TextField";
import MenuItem from "@mui/material/MenuItem";
import Typography from "@mui/material/Typography";
import { useEffect, useRef, useState } from "react";
import type { Product } from "@/entities/product";
import { formatPrice } from "@/shared/lib/money";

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
  | { id: string; role: "user"; text: string }
  | { id: string; role: "assistant"; text: string; degraded?: boolean }
  | { id: string; role: "tool"; tool: string; summary: string }
  | { id: string; role: "cards"; cards: Product[] };

type TierChoice = "auto" | "fast" | "standard";

const TIER_LABELS: Record<TierChoice, string> = {
  auto: "Авто",
  fast: "Быстро",
  standard: "Умно",
};

function randomId(): string {
  if (typeof crypto !== "undefined" && "randomUUID" in crypto) {
    return crypto.randomUUID();
  }
  return `id-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;
}

function newSessionId(): string {
  return randomId();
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
    // Scrolling on busy too: the «печатает…» bubble changes the viewport.
    // oxlint-disable-next-line react/exhaustive-effect-dependencies
  }, [messages, busy]);

  async function send() {
    const text = input.trim();
    if (!text || busy) {
      return;
    }
    setInput("");
    setError(null);
    setBusy(true);
    setMessages((m) => [...m, { id: randomId(), role: "user", text }]);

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
            return [...m, { id: randomId(), role: "assistant", text: ev.text ?? "" }];
          });
        } else if (ev.kind === "tool_started" || ev.kind === "tool_finished") {
          setMessages((m) => [
            ...m,
            { id: randomId(), role: "tool", tool: ev.tool ?? "", summary: ev.tool_summary ?? "" },
          ]);
        } else if (ev.kind === "cards" && ev.cards?.length) {
          setMessages((m) => [...m, { id: randomId(), role: "cards", cards: ev.cards ?? [] }]);
        } else if (ev.kind === "tier" && ev.degraded) {
          setMessages((m) => [
            ...m,
            { id: randomId(), role: "assistant", text: "Модель временно недоступна — отвечаю поиском по каталогу.", degraded: true },
          ]);
        } else if (ev.kind === "error") {
          setError(ev.err_text || "Что-то пошло не так");
        }
      };

      // Frames are separated by a blank line; each carries `event:` + `data:`.
      for (;;) {
        // SSE streaming: one await per frame is the point of this loop.
        // oxlint-disable-next-line no-await-in-loop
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
      <Fab
        color="primary"
        onClick={() => setOpen((o) => !o)}
        aria-label={open ? "Закрыть чат с ассистентом" : "Открыть чат с ассистентом"}
        sx={{ position: "fixed", bottom: { xs: 84, md: 20 }, right: { xs: 12, md: 20 }, zIndex: 50 }}
      >
        <Box component="span" sx={{ fontSize: 22 }}>
          {open ? "✕" : "💬"}
        </Box>
      </Fab>

      {open ? (
        <Paper
          component="section"
          aria-label="Чат с ассистентом"
          elevation={8}
          sx={{
            position: "fixed",
            bottom: { xs: 152, md: 96 },
            right: 20,
            zIndex: 50,
            height: 560,
            width: { xs: "calc(100vw - 2.5rem)", sm: 400 },
            display: "flex",
            flexDirection: "column",
            overflow: "hidden",
            borderRadius: 4,
          }}
        >
          <Box sx={{ display: "flex", alignItems: "center", gap: 1, bgcolor: "primary.main", px: 2, py: 1.5, color: "primary.contrastText" }}>
            <Box sx={{ flex: 1 }}>
              <Typography variant="body2" sx={{ fontWeight: 700 }}>
                Ассистент Hypermarket
              </Typography>
              <Typography variant="caption" sx={{ color: "rgba(255,255,255,0.7)" }}>
                Подберёт товар и ответит на вопросы
              </Typography>
            </Box>
            <Select
              aria-label="Режим ассистента"
              value={tier}
              onChange={(e) => setTier(e.target.value as TierChoice)}
              size="small"
              variant="outlined"
              // The default menu modal-locks the page scroll (overflow:hidden
              // on body) — on phones that freezes the whole page behind the
              // chat. Keep the page scrollable while the tier menu is open.
              MenuProps={{ disableScrollLock: true }}
              sx={{
                fontSize: 12,
                bgcolor: "rgba(255,255,255,0.15)",
                borderRadius: 2,
                "& .MuiOutlinedInput-notchedOutline": { border: "none" },
                "& .MuiSelect-select": { py: 0.5, px: 1, color: "inherit" },
              }}
            >
              {(Object.keys(TIER_LABELS) as TierChoice[]).map((t) => (
                <MenuItem key={t} value={t} sx={{ fontSize: 12 }}>
                  {TIER_LABELS[t]}
                </MenuItem>
              ))}
            </Select>
          </Box>

          <Box
            ref={scrollRef}
            sx={{ flex: 1, overflowY: "auto", bgcolor: "background.default", p: 1.5, display: "flex", flexDirection: "column", gap: 1 }}
          >
            {messages.length === 0 ? (
              <Paper variant="outlined" sx={{ p: 1.5, borderRadius: 3 }}>
                <Typography variant="body2" sx={{ fontWeight: 500, mb: 0.5 }}>
                  Здравствуйте! 👋
                </Typography>
                <Typography variant="body2" color="text.secondary">
                  Спросите, например: «какие есть в продаже коврики для ванны» или «подбери мне части для ПК».
                </Typography>
              </Paper>
            ) : (
              messages.map((m) => {
                if (m.role === "user") {
                  return (
                    <Box key={m.id} sx={{ display: "flex", justifyContent: "flex-end" }}>
                      <Typography
                        variant="body2"
                        sx={{
                          maxWidth: "85%",
                          whiteSpace: "pre-wrap",
                          px: 1.5,
                          py: 1,
                          borderRadius: 4,
                          borderBottomRightRadius: 1,
                          bgcolor: "primary.main",
                          color: "primary.contrastText",
                        }}
                      >
                        {m.text}
                      </Typography>
                    </Box>
                  );
                }
                if (m.role === "tool") {
                  return (
                    <Typography key={m.id} variant="caption" color="text.secondary" sx={{ textAlign: "center" }}>
                      🔧 {m.tool}: {m.summary}
                    </Typography>
                  );
                }
                if (m.role === "cards") {
                  return (
                    <Box key={m.id} sx={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: 1 }}>
                      {m.cards.slice(0, 6).map((p) => (
                        <Paper key={p.id} variant="outlined" sx={{ p: 1, borderRadius: 3 }}>
                          <Typography variant="caption" sx={{ fontWeight: 500, display: "-webkit-box", WebkitLineClamp: 2, WebkitBoxOrient: "vertical", overflow: "hidden" }}>
                            {p.title}
                          </Typography>
                          <Typography variant="body2" sx={{ fontWeight: 700, mt: 0.5 }}>
                            {formatPrice(p.price)}
                          </Typography>
                          <Typography variant="caption" color="text.secondary">
                            {p.brand}
                          </Typography>
                        </Paper>
                      ))}
                    </Box>
                  );
                }
                return (
                  <Box key={m.id} sx={{ display: "flex", justifyContent: "flex-start" }}>
                    <Typography
                      variant="body2"
                      sx={{
                        maxWidth: "85%",
                        whiteSpace: "pre-wrap",
                        px: 1.5,
                        py: 1,
                        borderRadius: 4,
                        borderBottomLeftRadius: 1,
                        bgcolor: m.degraded ? "warning.light" : "background.paper",
                        color: m.degraded ? "warning.dark" : "text.primary",
                        border: "1px solid",
                        borderColor: m.degraded ? "warning.light" : "divider",
                      }}
                    >
                      {m.text}
                    </Typography>
                  </Box>
                );
              })
            )}
            {busy ? (
              <Typography variant="caption" color="text.secondary" sx={{ textAlign: "center" }}>
                Ассистент печатает…
              </Typography>
            ) : null}
          </Box>

          {error ? (
            <Typography variant="caption" sx={{ px: 1.5, py: 1, bgcolor: "error.main", color: "common.white", opacity: 0.9, display: "block" }}>
              {error}
            </Typography>
          ) : null}

          <Box sx={{ display: "flex", gap: 1, p: 1.5, borderTop: "1px solid", borderColor: "divider" }}>
            <TextField
              fullWidth
              size="small"
              value={input}
              onChange={(e) => setInput(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter" && !e.shiftKey) {
                  e.preventDefault();
                  void send();
                }
              }}
              placeholder="Спросите что-нибудь…"
            />
            <IconButton
              onClick={() => void send()}
              disabled={busy || !input.trim()}
              aria-label="Отправить"
              color="primary"
            >
              ➤
            </IconButton>
          </Box>
        </Paper>
      ) : null}
    </>
  );
}
