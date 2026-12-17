"use client";

// Checkout page: cart summary + delivery choice (pickup point / courier) +
// free-text address + promo code → POST /api/v1/orders → order page with
// the saga rail.
import ShoppingBagIcon from "@mui/icons-material/ShoppingBag";
import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import FormControl from "@mui/material/FormControl";
import FormControlLabel from "@mui/material/FormControlLabel";
import List from "@mui/material/List";
import ListItem from "@mui/material/ListItem";
import ListItemText from "@mui/material/ListItemText";
import Paper from "@mui/material/Paper";
import Radio from "@mui/material/Radio";
import RadioGroup from "@mui/material/RadioGroup";
import MenuItem from "@mui/material/MenuItem";
import TextField from "@mui/material/TextField";
import Typography from "@mui/material/Typography";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";

import { ListSkeleton } from "@/shared/ui/skeletons";
import { EmptyState } from "@/shared/ui/empty-state";
import { useToast } from "@/shared/ui/toast";
import { getSessionId } from "@/shared/lib/session";

const BROWSER_GATEWAY_URL =
  process.env.NEXT_PUBLIC_GATEWAY_URL ?? "http://localhost:8090";

type CartItem = { sku: string; quantity: number };
type PickupPoint = { id: string; title: string; city: string; address: string };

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

export default function CheckoutPage() {
  const router = useRouter();
  const toast = useToast();
  const [items, setItems] = useState<CartItem[] | null>(null);
  const [delivery, setDelivery] = useState<"pvz" | "courier">("courier");
  const [address, setAddress] = useState("");
  const [promo, setPromo] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [points, setPoints] = useState<PickupPoint[]>([]);
  const [addressFallback, setAddressFallback] = useState("");

  // ETA: honest demo computation — the network has no real logistics yet.
  const eta = (() => {
    const from = new Date();
    const add = delivery === "pvz" ? 2 : 3;
    from.setDate(from.getDate() + add);
    const to = new Date(from);
    to.setDate(to.getDate() + 2);
    const fmt = (d: Date) => d.toLocaleDateString("ru-RU", { day: "numeric", month: "long" });
    return `${fmt(from)} — ${fmt(to)}`;
  })();

  useEffect(() => {
    if (delivery !== "pvz" || points.length > 0) {
      return;
    }
    fetch(`${BROWSER_GATEWAY_URL}/api/v1/pickup-points`)
      .then((r) => (r.ok ? r.json() : Promise.reject(new Error(String(r.status)))))
      .then((d) => setPoints(d ?? []))
      .catch(() => undefined);
  }, [delivery, points.length]);

  useEffect(() => {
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
          setItems([]);
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, []);

  async function confirm() {
    if (delivery === "courier" && address.trim() === "") {
      setError("Укажите адрес доставки");
      return;
    }
    setError("");
    setBusy(true);
    try {
      const res = await fetch(`${BROWSER_GATEWAY_URL}/api/v1/orders`, {
        method: "POST",
        headers: authHeaders("application/json"),
        body: JSON.stringify({
          idempotency_key: getSessionId() + "-" + Date.now(),
          items,
          delivery_method: delivery,
          address:
            delivery === "pvz"
              ? `ПВЗ: ${address.trim() || "ближайший пункт выдачи"}`
              : address.trim(),
          promo_code: promo.trim(),
        }),
      });
      const body = (await res.json().catch(() => ({}))) as { id?: string; error?: string };
      if (!res.ok || !body.id) {
        throw new Error(body.error ?? `gateway ${res.status}`);
      }
      await fetch(`${BROWSER_GATEWAY_URL}/api/v1/cart`, {
        method: "DELETE",
        headers: authHeaders(),
      });
      toast("Заказ оформлен — сага запущена");
      router.push(`/orders/${body.id}`);
    } catch (e) {
      const msg = e instanceof Error ? e.message : "checkout failed";
      setError(msg);
      toast(msg, "error");
      setBusy(false);
    }
  }

  if (items === null) {
    return <ListSkeleton rows={3} />;
  }

  if (items.length === 0) {
    return (
      <EmptyState
        icon={<ShoppingBagIcon sx={{ fontSize: 56 }} />}
        title="Корзина пуста"
        text="Сначала соберите заказ — чекаут откроется автоматически."
        action={{ label: "В каталог", href: "/" }}
      />
    );
  }

  return (
    <Box sx={{ display: "flex", flexDirection: "column", gap: 2.5, maxWidth: 720, mx: "auto" }}>
      <Typography variant="h5" component="h1" sx={{ fontWeight: 700 }}>
        Оформление заказа
      </Typography>
      {error ? <Alert severity="warning">{error}</Alert> : null}

      <Paper variant="outlined" sx={{ borderRadius: 3 }}>
        <List sx={{ py: 0 }}>
          {items.map((it) => (
            <ListItem key={it.sku} divider>
              <ListItemText primary={it.sku} secondary={`× ${it.quantity}`} />
            </ListItem>
          ))}
        </List>
      </Paper>

      <Paper variant="outlined" sx={{ borderRadius: 3, p: 2.5, display: "flex", flexDirection: "column", gap: 2 }}>
        <FormControl>
          <Typography variant="subtitle2" sx={{ mb: 1 }}>
            Доставка
          </Typography>
          <RadioGroup
            value={delivery}
            onChange={(_, v) => setDelivery(v as "pvz" | "courier")}
            sx={{ gap: 0.5 }}
          >
            <FormControlLabel value="pvz" control={<Radio />} label="Пункт выдачи" />
            <FormControlLabel value="courier" control={<Radio />} label="Курьер до двери" />
          </RadioGroup>
        </FormControl>
        {delivery === "pvz" ? (
          <TextField
            select
            label="Пункт выдачи"
            fullWidth
            value={address}
            onChange={(e) => setAddress(e.target.value)}
          >
            {points.map((pt) => (
              <MenuItem key={pt.id} value={`${pt.title}, ${pt.city}, ${pt.address}`}>
                {pt.title} — {pt.city}, {pt.address}
              </MenuItem>
            ))}
            {points.length === 0 ? (
              <MenuItem value="">Сеть пунктов недоступна — укажите адрес вручную ниже</MenuItem>
            ) : null}
          </TextField>
        ) : null}
        <TextField
          label={delivery === "pvz" ? "Комментарий (необязательно)" : "Адрес доставки"}
          placeholder={delivery === "pvz" ? "Например: заберу после 18:00" : "Улица, дом, квартира"}
          fullWidth
          value={delivery === "pvz" ? addressFallback : address}
          onChange={(e) => (delivery === "pvz" ? setAddressFallback(e.target.value) : setAddress(e.target.value))}
        />
        <Typography variant="body2" color="text.secondary">
          Ожидаемая доставка: <strong>{eta}</strong>
        </Typography>
        <TextField
          label="Промокод (необязательно)"
          placeholder="OZON10"
          fullWidth
          value={promo}
          onChange={(e) => setPromo(e.target.value.toUpperCase())}
        />
      </Paper>

      <Button
        onClick={confirm}
        disabled={busy}
        loading={busy}
        variant="contained"
        size="large"
        fullWidth
      >
        {busy ? "Подтверждаем заказ…" : "Подтвердить заказ"}
      </Button>
      <Typography variant="caption" color="text.secondary" sx={{ textAlign: "center" }}>
        Заказ проходит сагу: резерв склада → оплата → статус на странице заказа.
      </Typography>
    </Box>
  );
}
