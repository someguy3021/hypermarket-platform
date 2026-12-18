"use client";

// Product-card Q&A (S5): the public questions list with an ask form.
// Client-side fetch against the browser gateway URL, same pattern as the
// review form — the service degrades to a quiet notice.
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Chip from "@mui/material/Chip";
import Divider from "@mui/material/Divider";
import TextField from "@mui/material/TextField";
import Typography from "@mui/material/Typography";
import { useCallback, useEffect, useState } from "react";

const GATEWAY =
  process.env.NEXT_PUBLIC_GATEWAY_URL ?? "http://localhost:8090";

type Question = {
  id: string;
  sku: string;
  author: string;
  text: string;
  answer_text?: string;
  answered_at?: string;
  created_at: string;
};

function dateRu(iso: string): string {
  return new Date(iso).toLocaleDateString("ru-RU", {
    day: "numeric",
    month: "long",
    year: "numeric",
  });
}

/* oxlint-disable react/set-state-in-effect -- fetch-on-mount client
   component: the setState inside the mount effect is the sanctioned
   client-only data loading pattern for this demo storefront. */
export function ProductQA({ sku }: { sku: string }) {
  const [questions, setQuestions] = useState<Question[] | null>(null);
  const [draft, setDraft] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    try {
      const res = await fetch(
        `${GATEWAY}/api/v1/products/${encodeURIComponent(sku)}/questions?limit=20`,
      );
      if (!res.ok) {
        throw new Error(String(res.status));
      }
      const data = (await res.json()) as { questions?: Question[] };
      setQuestions(data.questions ?? []);
    } catch {
      setQuestions([]);
      setNotice("Вопросы сейчас недоступны.");
    }
  }, [sku]);

  useEffect(() => {
    void load();
  }, [load]);

  async function ask() {
    const text = draft.trim();
    if (!text) {
      return;
    }
    setBusy(true);
    try {
      const token = localStorage.getItem("hm_access");
      const res = await fetch(
        `${GATEWAY}/api/v1/products/${encodeURIComponent(sku)}/questions`,
        {
          method: "POST",
          headers: {
            "Content-Type": "application/json",
            ...(token ? { Authorization: `Bearer ${token}` } : {}),
          },
          body: JSON.stringify({ text }),
        },
      );
      if (!res.ok) {
        throw new Error(String(res.status));
      }
      setDraft("");
      await load();
    } catch {
      setNotice("Не удалось отправить вопрос — попробуйте позже.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <Box>
      <Typography
        variant="caption"
        sx={{ fontWeight: 700, textTransform: "uppercase", letterSpacing: 1, color: "text.secondary" }}
      >
        Вопросы о товаре
      </Typography>
      {notice ? (
        <Typography variant="caption" color="text.disabled" sx={{ display: "block", mt: 0.5 }}>
          {notice}
        </Typography>
      ) : null}
      {questions && questions.length > 0 ? (
        <Box component="ul" sx={{ listStyle: "none", p: 0, m: 0, mt: 2, display: "flex", flexDirection: "column", gap: 1.5 }}>
          {questions.map((q) => (
            <Box key={q.id} component="li" sx={{ bgcolor: "background.default", borderRadius: 3, p: 2 }}>
              <Box sx={{ display: "flex", alignItems: "center", justifyContent: "space-between" }}>
                <Typography variant="body2" sx={{ fontWeight: 700 }}>{q.author}</Typography>
                <Typography variant="caption" color="text.disabled">{dateRu(q.created_at)}</Typography>
              </Box>
              <Typography variant="body2" color="text.secondary" sx={{ mt: 0.5, lineHeight: 1.6 }}>
                {q.text}
              </Typography>
              {q.answer_text ? (
                <Box sx={{ mt: 1, pt: 1, borderTop: "1px dashed", borderColor: "divider" }}>
                  <Box sx={{ display: "flex", alignItems: "center", gap: 1 }}>
                    <Chip size="small" color="primary" variant="outlined" label="Ответ магазина" />
                    <Typography variant="caption" color="text.disabled">
                      {q.answered_at ? dateRu(q.answered_at) : ""}
                    </Typography>
                  </Box>
                  <Typography variant="body2" sx={{ mt: 0.5, lineHeight: 1.6 }}>
                    {q.answer_text}
                  </Typography>
                </Box>
              ) : (
                <Typography variant="caption" color="text.disabled" sx={{ display: "block", mt: 0.5 }}>
                  Ждёт ответа продавца
                </Typography>
              )}
            </Box>
          ))}
        </Box>
      ) : questions !== null && questions.length === 0 ? (
        <Typography variant="body2" color="text.secondary" sx={{ mt: 1.5 }}>
          Вопросов пока нет — задайте первый!
        </Typography>
      ) : null}
      <Divider sx={{ my: 2 }} />
      <Box sx={{ display: "flex", gap: 1 }}>
        <TextField
          size="small"
          fullWidth
          placeholder="Задайте вопрос о товаре…"
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
        />
        <Button variant="outlined" onClick={() => void ask()} disabled={busy || !draft.trim()}>
          Спросить
        </Button>
      </Box>
    </Box>
  );
}
