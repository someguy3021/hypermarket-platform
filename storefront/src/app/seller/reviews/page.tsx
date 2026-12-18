"use client";

// Seller reviews: all reviews across the store with reply controls (S5).
// The demo platform has a single merchant, so the cabinet lists everything.
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Chip from "@mui/material/Chip";
import List from "@mui/material/List";
import ListItem from "@mui/material/ListItem";
import Paper from "@mui/material/Paper";
import Rating from "@mui/material/Rating";
import TextField from "@mui/material/TextField";
import Typography from "@mui/material/Typography";
import { useCallback, useEffect, useState } from "react";

import { SellerCabinetLayout } from "@/widgets/seller-cabinet";

type SellerReview = {
  id: string;
  sku: string;
  author: string;
  rating: number;
  text: string;
  created_at: string;
  reply_text?: string;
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
export default function SellerReviewsPage() {
  const [reviews, setReviews] = useState<SellerReview[] | null>(null);
  const [drafts, setDrafts] = useState<Record<string, string>>({});
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    try {
      // Store-wide listing through the seller-scope gateway route (the
      // storefront proxies /api/v1/seller/* to the gateway).
      const res = await fetch("/api/v1/seller/reviews?limit=100", {
        headers: authHeaders(),
      });
      if (!res.ok) {
        throw new Error(`gateway ${res.status}`);
      }
      const data = (await res.json()) as { reviews?: SellerReview[] };
      setReviews(data.reviews ?? []);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Отзывы недоступны");
    }
  }, []);

  useEffect(() => {
    void load();
    // oxlint-disable-next-line react/set-state-in-effect -- the listing
    // loader settles state once per mount.
  }, [load]);

  async function reply(reviewId: string) {
    const text = (drafts[reviewId] ?? "").trim();
    if (!text) {
      return;
    }
    const res = await fetch(`/api/v1/seller/reviews/${reviewId}/reply`, {
      method: "POST",
      headers: authHeaders("application/json"),
      body: JSON.stringify({ reply_text: text }),
    });
    if (res.ok) {
      setDrafts((d) => ({ ...d, [reviewId]: "" }));
      await load();
    } else {
      setError(`Не удалось сохранить ответ (${res.status})`);
    }
  }

  return (
    <SellerCabinetLayout>
      <Typography variant="h5" component="h1" sx={{ fontWeight: 700, mb: 2.5 }}>
        Отзывы
      </Typography>
      {error ? <Paper variant="outlined" sx={{ p: 2, borderRadius: 3, mb: 2, borderColor: "error.main" }}>{error}</Paper> : null}
      {reviews === null ? (
        <Typography variant="body2" color="text.secondary">Загрузка…</Typography>
      ) : reviews.length === 0 ? (
        <Typography variant="body2" color="text.secondary">Отзывов пока нет</Typography>
      ) : (
        <List sx={{ py: 0 }}>
          {reviews.map((rv) => (
            <ListItem
              key={rv.id}
              divider
              sx={{ flexDirection: "column", alignItems: "stretch", py: 2 }}
            >
              <Box sx={{ display: "flex", justifyContent: "space-between", alignItems: "center" }}>
                <Typography variant="body2" sx={{ fontWeight: 700 }}>
                  {rv.author}
                </Typography>
                <Chip size="small" label={`SKU ${rv.sku}`} variant="outlined" />
              </Box>
              <Box sx={{ display: "flex", alignItems: "center", gap: 1, my: 0.5 }}>
                <Rating value={rv.rating} readOnly size="small" />
                <Typography variant="caption" color="text.disabled">
                  {new Date(rv.created_at).toLocaleDateString("ru-RU")}
                </Typography>
              </Box>
              <Typography variant="body2" color="text.secondary">
                {rv.text}
              </Typography>
              {rv.reply_text ? (
                <Paper variant="outlined" sx={{ mt: 1, p: 1.5, borderRadius: 2 }}>
                  <Typography variant="caption" sx={{ fontWeight: 700, color: "primary.main" }}>
                    Ваш ответ
                  </Typography>
                  <Typography variant="body2" sx={{ mt: 0.25 }}>
                    {rv.reply_text}
                  </Typography>
                </Paper>
              ) : (
                <Box sx={{ display: "flex", gap: 1, mt: 1 }}>
                  <TextField
                    size="small"
                    fullWidth
                    placeholder="Ответ от лица магазина…"
                    value={drafts[rv.id] ?? ""}
                    onChange={(e) => setDrafts((d) => ({ ...d, [rv.id]: e.target.value }))}
                  />
                  <Button
                    variant="outlined"
                    onClick={() => void reply(rv.id)}
                    disabled={!(drafts[rv.id] ?? "").trim()}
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
