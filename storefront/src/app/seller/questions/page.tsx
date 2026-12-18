"use client";

// Seller Q&A (S5): every buyer question across the store with the single
// public answer composer.
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Chip from "@mui/material/Chip";
import List from "@mui/material/List";
import ListItem from "@mui/material/ListItem";
import Paper from "@mui/material/Paper";
import TextField from "@mui/material/TextField";
import Typography from "@mui/material/Typography";
import { useCallback, useEffect, useState } from "react";

import { SellerCabinetLayout } from "@/widgets/seller-cabinet";

type Question = {
  id: string;
  sku: string;
  author: string;
  text: string;
  answer_text?: string;
  created_at: string;
};

function authHeaders(contentType?: string): Record<string, string> {
  const headers: Record<string, string> = {};
  if (contentType) {
    headers["Content-Type"] = contentType;
  }
  const token = localStorage.getItem("hm_access");
  if (token) {
    headers["Authorization"] = `Bearer ${token}`;
  }
  return headers;
}

/* oxlint-disable react/set-state-in-effect -- fetch-on-mount client
   pages: the setState inside these mount effects is the sanctioned
   client-only data loading pattern for this demo storefront. */
export default function SellerQuestionsPage() {
  const [questions, setQuestions] = useState<Question[] | null>(null);
  const [drafts, setDrafts] = useState<Record<string, string>>({});
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    try {
      const res = await fetch("/api/v1/seller/questions?limit=100", {
        headers: authHeaders(),
      });
      if (!res.ok) {
        throw new Error(`gateway ${res.status}`);
      }
      const data = (await res.json()) as { questions?: Question[] };
      setQuestions(data.questions ?? []);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Вопросы недоступны");
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  async function answer(questionId: string) {
    const text = (drafts[questionId] ?? "").trim();
    if (!text) {
      return;
    }
    const res = await fetch(`/api/v1/seller/questions/${questionId}/answer`, {
      method: "POST",
      headers: authHeaders("application/json"),
      body: JSON.stringify({ answer_text: text }),
    });
    if (res.ok) {
      setDrafts((d) => ({ ...d, [questionId]: "" }));
      await load();
    } else {
      setError(`Не удалось сохранить ответ (${res.status})`);
    }
  }

  return (
    <SellerCabinetLayout>
      <Typography variant="h5" component="h1" sx={{ fontWeight: 700, mb: 2.5 }}>
        Вопросы покупателей
      </Typography>
      {error ? (
        <Paper variant="outlined" sx={{ p: 2, borderRadius: 3, mb: 2, borderColor: "error.main" }}>
          <Typography variant="body2" color="error">{error}</Typography>
        </Paper>
      ) : null}
      {questions === null ? (
        <Typography variant="body2" color="text.secondary">Загрузка…</Typography>
      ) : questions.length === 0 ? (
        <Typography variant="body2" color="text.secondary">Вопросов пока нет</Typography>
      ) : (
        <List sx={{ py: 0 }}>
          {questions.map((q) => (
            <ListItem
              key={q.id}
              divider
              sx={{ flexDirection: "column", alignItems: "stretch", py: 2 }}
            >
              <Box sx={{ display: "flex", justifyContent: "space-between", alignItems: "center", width: "100%" }}>
                <Typography variant="body2" sx={{ fontWeight: 700 }}>{q.author}</Typography>
                <Chip size="small" variant="outlined" label={`SKU ${q.sku}`} />
              </Box>
              <Typography variant="body2" color="text.secondary" sx={{ mt: 0.5 }}>
                {q.text}
              </Typography>
              {q.answer_text ? (
                <Paper variant="outlined" sx={{ mt: 1, p: 1.5, borderRadius: 2 }}>
                  <Typography variant="caption" sx={{ fontWeight: 700, color: "primary.main" }}>
                    Ваш ответ
                  </Typography>
                  <Typography variant="body2" sx={{ mt: 0.25 }}>{q.answer_text}</Typography>
                </Paper>
              ) : (
                <Box sx={{ display: "flex", gap: 1, mt: 1 }}>
                  <TextField
                    size="small"
                    fullWidth
                    placeholder="Ответ от лица магазина…"
                    value={drafts[q.id] ?? ""}
                    onChange={(e) => setDrafts((d) => ({ ...d, [q.id]: e.target.value }))}
                  />
                  <Button
                    variant="outlined"
                    onClick={() => void answer(q.id)}
                    disabled={!(drafts[q.id] ?? "").trim()}
                  >
                    Ответить
                  </Button>
                </Box>
              )}
            </ListItem>
          ))}
        </List>
      )}
    </SellerCabinetLayout>
  );
}
