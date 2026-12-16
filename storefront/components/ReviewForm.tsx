"use client";

// Review form on the product card page. Author is optional (guest reviews
// render as «Гость») — identity-bound authors arrive with the auth stage.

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
    <div className="space-y-2 rounded-xl bg-slate-50 p-4 ring-1 ring-slate-100">
      <div className="flex flex-wrap items-center gap-2">
        <input
          value={author}
          onChange={(e) => setAuthor(e.target.value)}
          placeholder="Ваше имя (необязательно)"
          className="w-48 rounded-lg border border-slate-200 px-3 py-2 text-sm outline-none focus:border-[#005bff]"
        />
        <select
          value={rating}
          onChange={(e) => setRating(Number(e.target.value))}
          className="rounded-lg border border-slate-200 px-3 py-2 text-sm outline-none focus:border-[#005bff]"
        >
          {[5, 4, 3, 2, 1].map((n) => (
            <option key={n} value={n}>
              {"★".repeat(n)} {n}
            </option>
          ))}
        </select>
      </div>
      <textarea
        value={text}
        onChange={(e) => setText(e.target.value)}
        placeholder="Поделитесь впечатлениями о товаре…"
        rows={3}
        className="w-full rounded-lg border border-slate-200 px-3 py-2 text-sm outline-none focus:border-[#005bff]"
      />
      <button
        onClick={submit}
        disabled={state === "busy" || text.trim() === ""}
        className="rounded-lg bg-[#005bff] px-4 py-2 text-sm font-semibold text-white transition hover:opacity-90 disabled:opacity-50"
      >
        {state === "busy"
          ? "Отправляем…"
          : state === "done"
            ? "Спасибо! Отзыв опубликован ✓"
            : state === "error"
              ? "Ошибка, попробуйте ещё"
              : "Оставить отзыв"}
      </button>
    </div>
  );
}
