"use client";

// Review form on the product card page. Author is optional (guest reviews
// render as «Гость») — identity-bound authors arrive with the auth stage.

import Button from "@mui/material/Button";
import Paper from "@mui/material/Paper";
import Rating from "@mui/material/Rating";
import TextField from "@mui/material/TextField";
import { useRouter } from "next/navigation";
import { useState } from "react";

const BROWSER_GATEWAY_URL =
  process.env.NEXT_PUBLIC_GATEWAY_URL ?? "http://localhost:8090";

export function ReviewForm({ sku }: { sku: string }) {
  const router = useRouter();
  const [author, setAuthor] = useState("");
  const [rating, setRating] = useState(5);
  const [text, setText] = useState("");
  const [state, setState] = useState<"idle" | "busy" | "done" | "error">("idle");

  async function submit() {
    setState("busy");
    try {
      const res = await fetch(`${BROWSER_GATEWAY_URL}/api/v1/reviews`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ sku, author, rating, text }),
      });
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        throw new Error(body.error ?? `gateway ${res.status}`);
      }
      setState("done");
      setText("");
      // The page is an RSC render — refresh re-runs it with the new review.
      router.refresh();
    } catch {
      setState("error");
    }
    setTimeout(() => setState("idle"), 2000);
  }

  return (
    <Paper variant="outlined" sx={{ p: 2, display: "flex", flexDirection: "column", gap: 2 }}>
      <div className="flex flex-wrap items-center gap-2">
        <TextField
          size="small"
          value={author}
          onChange={(e) => setAuthor(e.target.value)}
          placeholder="Ваше имя (необязательно)"
          sx={{ width: 200 }}
        />
        <Rating
          name="review-rating"
          value={rating}
          onChange={(_, value) => setRating(value ?? 5)}
        />
      </div>
      <TextField
        value={text}
        onChange={(e) => setText(e.target.value)}
        placeholder="Поделитесь впечатлениями о товаре…"
        rows={3}
        multiline
      />
      <div>
        <Button
          onClick={submit}
          variant="contained"
          loading={state === "busy"}
          disabled={text.trim() === ""}
        >
          {state === "done"
            ? "Спасибо! Отзыв опубликован ✓"
            : state === "error"
              ? "Ошибка, попробуйте ещё"
              : "Оставить отзыв"}
        </Button>
      </div>
    </Paper>
  );
}
