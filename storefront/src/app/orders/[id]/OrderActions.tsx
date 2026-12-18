"use client";

// Order page actions: cancel (compensation) for pending/reserved orders and
// repeat (flows the items back into the cart).
import ReplayIcon from "@mui/icons-material/Replay";
import UndoIcon from "@mui/icons-material/Undo";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import { useRouter } from "next/navigation";
import { useState } from "react";

import { useToast } from "@/shared/ui/toast";
import { getSessionId } from "@/shared/lib/session";

const GATEWAY = process.env.NEXT_PUBLIC_GATEWAY_URL ?? "http://localhost:8090";

function authHeaders(contentType?: string): Record<string, string> {
  const headers: Record<string, string> = { "X-Session-Id": getSessionId() };
  if (contentType) {
    headers["Content-Type"] = contentType;
  }
  const token = localStorage.getItem("hm_access");
  if (token) {
    headers["Authorization"] = `Bearer ${token}`;
  }
  return headers;
}

export function OrderActions({
  id,
  status,
  items,
}: {
  id: string;
  status: string;
  items: { sku: string; quantity: number }[];
}) {
  const router = useRouter();
  const toast = useToast();
  const [busy, setBusy] = useState(false);

  const cancellable = status === "pending" || status === "reserved";

  async function cancel() {
    setBusy(true);
    try {
      const res = await fetch(`${GATEWAY}/api/v1/orders/${id}/cancel`, {
        method: "POST",
        headers: authHeaders(),
      });
      const body = (await res.json().catch(() => ({}))) as { error?: string };
      if (!res.ok) {
        throw new Error(body.error ?? `gateway ${res.status}`);
      }
      toast("Заказ отменён — резерв снят", "info");
      router.refresh();
    } catch (e) {
      toast(e instanceof Error ? e.message : "Не удалось отменить", "error");
    } finally {
      setBusy(false);
    }
  }

  async function repeat() {
    setBusy(true);
    try {
      for (const it of items) {
        // One POST per line keeps per-line stock errors attributable.
        // oxlint-disable-next-line no-await-in-loop
        await fetch(`${GATEWAY}/api/v1/cart/items`, {
          method: "POST",
          headers: authHeaders("application/json"),
          body: JSON.stringify({ sku: it.sku, quantity: it.quantity }),
        });
      }
      toast("Товары вернулись в корзину", "info");
      router.push("/cart");
    } catch {
      toast("Не удалось повторить заказ", "error");
      setBusy(false);
    }
  }

  return (
    <Box sx={{ display: "flex", gap: 1.5 }}>
      {cancellable ? (
        <Button
          variant="outlined"
          color="error"
          startIcon={<UndoIcon />}
          disabled={busy}
          loading={busy}
          onClick={cancel}
        >
          Отменить заказ
        </Button>
      ) : null}
      <Button
        variant="outlined"
        startIcon={<ReplayIcon />}
        disabled={busy}
        onClick={repeat}
      >
        Повторить заказ
      </Button>
    </Box>
  );
}
