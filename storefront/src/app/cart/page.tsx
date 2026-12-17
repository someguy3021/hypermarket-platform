"use client";

import AddIcon from "@mui/icons-material/Add";
import DeleteIcon from "@mui/icons-material/Delete";
import RemoveIcon from "@mui/icons-material/Remove";
import ShoppingBagIcon from "@mui/icons-material/ShoppingBag";
import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import IconButton from "@mui/material/IconButton";
import List from "@mui/material/List";
import ListItem from "@mui/material/ListItem";
import ListItemText from "@mui/material/ListItemText";
import Typography from "@mui/material/Typography";
import NextLink from "next/link";
import { useEffect, useState } from "react";

import { ListSkeleton } from "@/shared/ui/skeletons";
import { EmptyState } from "@/shared/ui/empty-state";
import { getSessionId } from "@/shared/lib/session";

const BROWSER_GATEWAY_URL =
  process.env.NEXT_PUBLIC_GATEWAY_URL ?? "http://localhost:8090";

type CartItem = { sku: string; quantity: number };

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

async function mutateQty(sku: string, quantity: number) {
  await fetch(`${BROWSER_GATEWAY_URL}/api/v1/cart/items`, {
    method: "PATCH",
    headers: authHeaders("application/json"),
    body: JSON.stringify({ sku, quantity }),
  });
}

async function removeLine(sku: string) {
  await fetch(`${BROWSER_GATEWAY_URL}/api/v1/cart/items`, {
    method: "DELETE",
    headers: authHeaders("application/json"),
    body: JSON.stringify({ sku }),
  });
}

export default function CartPage() {
  const [items, setItems] = useState<CartItem[] | null>(null);
  const [error, setError] = useState("");

  const reload = () => {
    setItems(null);
    setLoadTick((t) => t + 1);
  };

  const [loadTick, setLoadTick] = useState(0);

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
                divider
                secondaryAction={
                  <Box sx={{ display: "flex", alignItems: "center", gap: 0.5 }}>
                    <IconButton
                      size="small"
                      aria-label={`Убрать одну единицу ${it.sku}`}
                      onClick={async () => {
                        await mutateQty(it.sku, it.quantity - 1);
                        reload();
                      }}
                    >
                      <RemoveIcon fontSize="small" />
                    </IconButton>
                    <Typography variant="body2" sx={{ minWidth: 24, textAlign: "center" }}>
                      {it.quantity}
                    </Typography>
                    <IconButton
                      size="small"
                      aria-label={`Добавить одну единицу ${it.sku}`}
                      onClick={async () => {
                        await mutateQty(it.sku, it.quantity + 1);
                        reload();
                      }}
                    >
                      <AddIcon fontSize="small" />
                    </IconButton>
                    <IconButton
                      size="small"
                      aria-label={`Удалить ${it.sku}`}
                      onClick={async () => {
                        await removeLine(it.sku);
                        reload();
                      }}
                    >
                      <DeleteIcon fontSize="small" color="error" />
                    </IconButton>
                  </Box>
                }
              >
                <ListItemText primary={it.sku} slotProps={{ primary: { sx: { fontWeight: 500 } } }} />
              </ListItem>
            ))}
          </List>
          <Button
            component={NextLink}
            href="/checkout"
            variant="contained"
            size="large"
            fullWidth
          >
            Оформить заказ
          </Button>
        </>
      )}
    </Box>
  );
}
