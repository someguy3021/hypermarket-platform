"use client";

// Order history for the signed-in customer. The access token lives in
// localStorage (client-side session), so this page is a client component —
// RSC pages cannot see the browser's token. Empty token → sign-in prompt.

import PersonIcon from "@mui/icons-material/Person";
import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Chip from "@mui/material/Chip";
import List from "@mui/material/List";
import ListItem from "@mui/material/ListItem";
import ListItemButton from "@mui/material/ListItemButton";
import ListItemText from "@mui/material/ListItemText";
import Typography from "@mui/material/Typography";
import NextLink from "next/link";
import { useEffect, useState } from "react";

import { formatPrice } from "@/shared/lib/money";
import type { Money } from "@/shared/lib/money";
import { EmptyState } from "@/shared/ui/empty-state";
import { ListSkeleton } from "@/shared/ui/skeletons";

const BROWSER_GATEWAY_URL =
  process.env.NEXT_PUBLIC_GATEWAY_URL ?? "http://localhost:8090";

type OrderRow = {
  id: string;
  status: string;
  total: Money;
  failure_reason?: string;
};

const STATUS_LABEL: Record<string, string> = {
  pending: "В обработке",
  reserved: "Зарезервирован",
  paid: "Оплачен",
  cancelled: "Отменён",
  failed: "Не удалось",
};

const STATUS_COLOR: Record<string, "warning" | "info" | "success" | "error" | "default"> = {
  pending: "warning",
  reserved: "info",
  paid: "success",
  cancelled: "default",
  failed: "error",
};

export default function OrdersPage() {
  const [orders, setOrders] = useState<OrderRow[] | null>(null);
  const [cursor, setCursor] = useState("");
  const [hasToken, setHasToken] = useState<boolean | null>(null);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    // Order history is client-side (the bearer token lives in the browser),
    // so the RSC page cannot preload it.
    let cancelled = false;
    (async () => {
      const token = localStorage.getItem("hm_access");
      if (!cancelled) {
        setHasToken(Boolean(token));
      }
      if (!token) {
        return;
      }
      try {
        const url = new URL(`${BROWSER_GATEWAY_URL}/api/v1/orders`);
        url.searchParams.set("limit", "20");
        const res = await fetch(url, {
          headers: { Authorization: `Bearer ${token}` },
        });
        if (res.status === 401) {
          // Stale token: the session is effectively signed out.
          localStorage.removeItem("hm_access");
          if (!cancelled) {
            setHasToken(false);
          }
          return;
        }
        if (!res.ok) {
          throw new Error(`gateway ${res.status}`);
        }
        const data = (await res.json()) as { orders: OrderRow[]; next_cursor?: string };
        if (!cancelled) {
          setOrders(data.orders);
          setCursor(data.next_cursor ?? "");
        }
      } catch (e) {
        if (!cancelled) {
          setError(e instanceof Error ? e.message : "orders unavailable");
        }
      } finally {
        if (!cancelled) {
          setLoading(false);
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, []);

  async function load(next: string) {
    const token = localStorage.getItem("hm_access") ?? "";
    setLoading(true);
    setError("");
    try {
      const url = new URL(`${BROWSER_GATEWAY_URL}/api/v1/orders`);
      url.searchParams.set("limit", "20");
      if (next) {
        url.searchParams.set("cursor", next);
      }
      const res = await fetch(url, {
        headers: { Authorization: `Bearer ${token}` },
      });
      if (!res.ok) {
        throw new Error(`gateway ${res.status}`);
      }
      const data = (await res.json()) as { orders: OrderRow[]; next_cursor?: string };
      setOrders((prev) => [...(prev ?? []), ...data.orders]);
      setCursor(data.next_cursor ?? "");
    } catch (e) {
      setError(e instanceof Error ? e.message : "orders unavailable");
    } finally {
      setLoading(false);
    }
  }

  if (hasToken === false) {
    return (
      <EmptyState
        icon={<PersonIcon sx={{ fontSize: 56 }} />}
        title="Мои заказы"
        text="История заказов доступна после входа."
        action={{ label: "Войти", href: "/login" }}
      />
    );
  }

  return (
    <Box sx={{ display: "flex", flexDirection: "column", gap: 2.5, maxWidth: 720, mx: "auto" }}>
      <Typography variant="h5" component="h1" sx={{ fontWeight: 700 }}>
        Мои заказы
      </Typography>
      {error ? <Alert severity="warning">{error}</Alert> : null}
      {orders === null ? (
        <ListSkeleton rows={5} />
      ) : orders.length === 0 ? (
        <EmptyState
          icon={<PersonIcon sx={{ fontSize: 56 }} />}
          title="Заказов пока нет"
          text="Оформите первый заказ — он появится в истории со статусом саги."
          action={{ label: "Перейти в каталог", href: "/" }}
        />
      ) : (
        <>
          <List sx={{ bgcolor: "background.paper", border: 1, borderColor: "divider", borderRadius: 3, py: 0 }}>
            {orders.map((o) => (
              <ListItem key={o.id} divider disableGutters disablePadding>
              <ListItemButton
                component={NextLink}
                href={`/orders/${o.id}`}
              >
                <ListItemText
                  primary={
                    <Typography variant="body2" sx={{ fontFamily: "monospace", fontWeight: 500 }}>
                      {o.id.slice(0, 8)}
                    </Typography>
                  }
                  secondary={
                    <Chip
                      size="small"
                      color={STATUS_COLOR[o.status] ?? "default"}
                      label={STATUS_LABEL[o.status] ?? o.status}
                      sx={{ mt: 0.5 }}
                    />
                  }
                />
                <Typography variant="body1" sx={{ fontWeight: 700 }}>
                  {formatPrice(o.total)}
                </Typography>
              </ListItemButton>
              </ListItem>
            ))}
          </List>
          {cursor ? (
            <Button
              onClick={() => {
                void load(cursor);
              }}
              disabled={loading}
              loading={loading}
              variant="outlined"
              fullWidth
            >
              {loading ? "Загрузка…" : "Показать ещё"}
            </Button>
          ) : null}
        </>
      )}
    </Box>
  );
}
