"use client";

import Button from "@mui/material/Button";
import { useState } from "react";

import { useToast } from "@/shared/ui/toast";
import { getSessionId } from "@/shared/lib/session";

// Browser-reachable gateway (the server-side fetch uses GATEWAY_BASE_URL —
// inside the compose network those are different addresses).
const BROWSER_GATEWAY_URL =
  process.env.NEXT_PUBLIC_GATEWAY_URL ?? "http://localhost:8090";

export function AddToCartButton({ sku }: { sku: string }) {
  const toast = useToast();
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
      if (res.ok) {
        toast("Товар добавлен в корзину");
      } else {
        toast("Не удалось добавить товар", "error");
      }
    } catch {
      setState("error");
      toast("Не удалось добавить товар", "error");
    }
    setTimeout(() => setState("idle"), 1500);
  }

  return (
    <Button
      onClick={add}
      variant="contained"
      fullWidth
      loading={state === "busy"}
      sx={{ whiteSpace: "nowrap" }}
    >
      {state === "done"
        ? "В корзине ✓"
        : state === "error"
          ? "Ошибка, попробуйте ещё"
          : "В корзину"}
    </Button>
  );
}
