"use client";

import { useState } from "react";

import { getSessionId } from "@/lib/session";

// Browser-reachable gateway (the server-side fetch uses GATEWAY_BASE_URL —
// inside the compose network those are different addresses).
const BROWSER_GATEWAY_URL =
  process.env.NEXT_PUBLIC_GATEWAY_URL ?? "http://localhost:8090";

export function AddToCartButton({ sku }: { sku: string }) {
  const [state, setState] = useState<"idle" | "busy" | "done" | "error">("idle");

  async function add() {
    setState("busy");
    try {
      const res = await fetch(`${BROWSER_GATEWAY_URL}/api/v1/cart/items`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "X-Session-Id": getSessionId(),
          // Signed-in customers own the user-keyed cart; guests stay on the
          // session-keyed one (the gateway resolves ownership).
          ...(localStorage.getItem("hm_access")
            ? { Authorization: `Bearer ${localStorage.getItem("hm_access")}` }
            : {}),
        },
        body: JSON.stringify({ sku, quantity: 1 }),
      });
      setState(res.ok ? "done" : "error");
    } catch {
      setState("error");
    }
    setTimeout(() => setState("idle"), 1500);
  }

  return (
    <button
      onClick={add}
      disabled={state === "busy"}
      className="mt-2 w-full rounded-lg bg-[#005bff] py-2 text-sm font-semibold text-white transition hover:opacity-90 disabled:opacity-50"
    >
      {state === "busy"
        ? "Добавляем…"
        : state === "done"
          ? "В корзине ✓"
          : state === "error"
            ? "Ошибка, попробуйте ещё"
            : "В корзину"}
    </button>
  );
}
