"use client";

import ShoppingBagIcon from "@mui/icons-material/ShoppingBag";
import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import List from "@mui/material/List";
import ListItem from "@mui/material/ListItem";
import ListItemText from "@mui/material/ListItemText";
import Typography from "@mui/material/Typography";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";

import { ListSkeleton } from "@/shared/ui/skeletons";
import { EmptyState } from "@/shared/ui/empty-state";
import { getSessionId } from "@/shared/lib/session";

const BROWSER_GATEWAY_URL =
  process.env.NEXT_PUBLIC_GATEWAY_URL ?? "http://localhost:8090";

type CartItem = { sku: string; quantity: number };
type Order = { id: string };

// Session (and, for signed-in customers, bearer) headers for browser calls
// into the gateway.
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

export default function CartPage() {
  const router = useRouter();
  const [items, setItems] = useState<CartItem[] | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    // Client-side cart fetch: the session/bearer headers live in the
    // browser, so this cannot be an RSC fetch.
    let cancelled = false;
    (async () => {
      try {
        const res = await fetch(`${BROWSER_GATEWAY_URL}/api/v1/cart`, {
          headers: authHeaders(),
        });
        const data = await res.json();
        if (!cancelled) {
          setItems(data.items ?? []);
        }
      } catch {
        if (!cancelled) {
          setError("Корзина недоступна");
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, []);

  async function checkout() {
    setBusy(true);
    setError("");
    try {
      const res = await fetch(`${BROWSER_GATEWAY_URL}/api/v1/orders`, {
        method: "POST",
        headers: authHeaders("application/json"),
        body: JSON.stringify({
          idempotency_key: getSessionId() + "-" + Date.now(),
          items: items,
        }),
      });
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        throw new Error(body.error ?? `gateway ${res.status}`);
      }
      const order: Order = await res.json();
      await fetch(`${BROWSER_GATEWAY_URL}/api/v1/cart`, {
        method: "DELETE",
        headers: authHeaders(),
      });
      setItems([]);
      // The order page renders the saga status; it polls nothing — refresh
      // shows the settled state (paid) once the saga lands.
      router.push(`/orders/${order.id}`);
    } catch (e) {
      setError(e instanceof Error ? e.message : "checkout failed");
    } finally {
      setBusy(false);
    }
  }

  return (
    <Box sx={{ display: "flex", flexDirection: "column", gap: 2.5 }}>
      <Typography variant="h5" component="h1" sx={{ fontWeight: 700 }}>
        Корзина
      </Typography>
      {error ? <Alert severity="warning">{error}</Alert> : null}
      {items === null ? (
        <ListSkeleton rows={3} />
      ) : items.length === 0 ? (
        <EmptyState
          icon={<ShoppingBagIcon sx={{ fontSize: 56 }} />}
          title="Пусто"
          text="Добавьте что-нибудь из каталога — товары появятся здесь."
          action={{ label: "Перейти в каталог", href: "/" }}
        />
      ) : (
        <>
          <List sx={{ bgcolor: "background.paper", border: 1, borderColor: "divider", borderRadius: 3, py: 0 }}>
            {items.map((it) => (
              <ListItem
                key={it.sku}
                secondaryAction={
                  <Typography variant="body2" color="text.secondary">
                    × {it.quantity}
                  </Typography>
                }
                divider
              >
                <ListItemText primary={it.sku} slotProps={{ primary: { sx: { fontWeight: 500 } } }} />
              </ListItem>
            ))}
          </List>
          <Button
            onClick={checkout}
            disabled={busy}
            loading={busy}
            variant="contained"
            size="large"
            fullWidth
          >
            {busy ? "Оформляем заказ (сага: резерв → оплата)…" : "Оформить заказ"}
          </Button>
        </>
      )}
    </Box>
  );
}
