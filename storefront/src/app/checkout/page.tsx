"use client";

// Checkout page: enriched cart lines (image, title, price per line), the
// delivery choice (courier address / pickup point from the live network),
// ETA, promo code and a sticky order summary with the subtotal → POST
// /api/v1/orders → order page with the saga rail.
import ShoppingBagIcon from "@mui/icons-material/ShoppingBag";
import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Divider from "@mui/material/Divider";
import FormControl from "@mui/material/FormControl";
import FormControlLabel from "@mui/material/FormControlLabel";
import List from "@mui/material/List";
import ListItem from "@mui/material/ListItem";
import MenuItem from "@mui/material/MenuItem";
import Paper from "@mui/material/Paper";
import Radio from "@mui/material/Radio";
import RadioGroup from "@mui/material/RadioGroup";
import TextField from "@mui/material/TextField";
import Typography from "@mui/material/Typography";
import Image from "next/image";
import NextLink from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";

import { ListSkeleton } from "@/shared/ui/skeletons";
import { EmptyState } from "@/shared/ui/empty-state";
import { useToast } from "@/shared/ui/toast";
import { formatPrice } from "@/shared/lib/money";
import { getSessionId } from "@/shared/lib/session";

const BROWSER_GATEWAY_URL =
  process.env.NEXT_PUBLIC_GATEWAY_URL ?? "http://localhost:8090";

type CartItem = { sku: string; quantity: number };
type Product = {
  id: string;
  sku: string;
  title: string;
  brand: string;
  image_url: string;
  price: { minor_units: number; currency: string };
};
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
  const [products, setProducts] = useState<Record<string, Product>>({});
  const [delivery, setDelivery] = useState<"pvz" | "courier">("courier");
  const [address, setAddress] = useState("");
  const [comment, setComment] = useState("");
  const [promo, setPromo] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [points, setPoints] = useState<PickupPoint[]>([]);

  // ETA: honest demo computation — the network has no real logistics yet.
  // Computed in an effect to keep render pure (rule: react/purity).
  // ETA: honest demo computation — the network has no real logistics yet.
  /* oxlint-disable react/set-state-in-effect -- the ETA seeds from
     wall-clock "now" (an impure read) and must recompute when the
     delivery method changes; seeded-in-effect is the sanctioned client
     pattern for this demo storefront. */
  const [eta, setEta] = useState("");
  useEffect(() => {
    const from = new Date();
    from.setDate(from.getDate() + (delivery === "pvz" ? 2 : 3));
    const to = new Date(from);
    to.setDate(to.getDate() + 2);
    const fmt = (d: Date) => d.toLocaleDateString("ru-RU", { day: "numeric", month: "long" });
    setEta(`${fmt(from)} — ${fmt(to)}`);
  }, [delivery]);
  /* oxlint-enable react/set-state-in-effect */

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

  // Enrich SKU lines into full cards (best effort).
  useEffect(() => {
    if (!items || items.length === 0) {
      return;
    }
    let cancelled = false;
    (async () => {
      try {
        const skus = items.map((i) => i.sku).join(",");
        const res = await fetch(
          `${BROWSER_GATEWAY_URL}/api/v1/products/by-skus?skus=${encodeURIComponent(skus)}`,
        );
        if (!res.ok || cancelled) {
          return;
        }
        const data = (await res.json()) as Product[];
        const bySku: Record<string, Product> = {};
        for (const p of data) {
          bySku[p.sku] = p;
        }
        if (!cancelled) {
          setProducts(bySku);
        }
      } catch {
        // Degraded: bare SKU lines stay.
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [items]);

  const lines = (items ?? []).map((it) => {
    const product = products[it.sku];
    return { sku: it.sku, quantity: it.quantity, product };
  });
  const subtotal = lines.reduce(
    (acc, l) => (l.product ? acc + l.product.price.minor_units * l.quantity : acc),
    0,
  );
  const currency = lines.find((l) => l.product)?.product?.price.currency ?? "RUB";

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
    <Box sx={{ display: "flex", flexDirection: "column", gap: 2.5 }}>
      <Typography variant="h5" component="h1" sx={{ fontWeight: 700 }}>
        Оформление заказа
      </Typography>
      {error ? <Alert severity="warning">{error}</Alert> : null}

      <Box
        sx={{
          display: "grid",
          gridTemplateColumns: { xs: "1fr", md: "1fr 340px" },
          gap: 2.5,
          alignItems: "start",
        }}
      >
        <Box sx={{ display: "flex", flexDirection: "column", gap: 2.5 }}>
          <Paper variant="outlined" sx={{ borderRadius: 3 }}>
            <Typography
              variant="caption"
              sx={{ display: "block", px: 2, pt: 1.5, fontWeight: 700, textTransform: "uppercase", letterSpacing: 1, color: "text.secondary" }}
            >
              Ваш заказ
            </Typography>
            <List sx={{ py: 0 }}>
              {lines.map((l) => {
                const p = l.product;
                const lineSum = p ? p.price.minor_units * l.quantity : null;
                const linePrice = p ? formatPrice(p.price) : "";
                return (
                  <ListItem key={l.sku} divider sx={{ py: 1.5 }}>
                    {p?.image_url ? (
                      <Box
                        sx={{
                          position: "relative",
                          width: 64,
                          height: 64,
                          borderRadius: 2,
                          overflow: "hidden",
                          mr: 2,
                          bgcolor: "background.default",
                          flexShrink: 0,
                        }}
                      >
                        <Image
                          src={p.image_url}
                          alt={p.title}
                          fill
                          sizes="64px"
                          style={{ objectFit: "cover" }}
                        />
                      </Box>
                    ) : (
                      <Box
                        sx={{
                          width: 64,
                          height: 64,
                          borderRadius: 2,
                          bgcolor: "background.default",
                          mr: 2,
                          flexShrink: 0,
                          display: "flex",
                          alignItems: "center",
                          justifyContent: "center",
                        }}
                      >
                        <ShoppingBagIcon sx={{ color: "text.disabled" }} />
                      </Box>
                    )}
                    <Box sx={{ minWidth: 0, flexGrow: 1 }}>
                      {p ? (
                        <Typography
                          component={NextLink}
                          href={`/product/${p.id}`}
                          variant="body2"
                          sx={{ fontWeight: 600, color: "text.primary", textDecoration: "none" }}
                        >
                          {p.title}
                        </Typography>
                      ) : (
                        <Typography variant="body2" sx={{ fontWeight: 500 }}>
                          {l.sku}
                        </Typography>
                      )}
                      <Typography variant="caption" color="text.secondary">
                        {linePrice ? `${linePrice} × ${l.quantity}` : `× ${l.quantity}`}
                      </Typography>
                    </Box>
                    {lineSum !== null ? (
                      <Typography variant="body2" sx={{ fontWeight: 700, ml: "auto" }}>
                        {formatPrice({ minor_units: lineSum, currency: p.price.currency })}
                      </Typography>
                    ) : null}
                  </ListItem>
                );
              })}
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
              value={delivery === "pvz" ? comment : address}
              onChange={(e) => (delivery === "pvz" ? setComment(e.target.value) : setAddress(e.target.value))}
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
        </Box>

        <Paper
          variant="outlined"
          sx={{ borderRadius: 3, p: 2.5, position: { md: "sticky" }, top: { md: 88 }, display: "flex", flexDirection: "column", gap: 1 }}
        >
          <Typography
            variant="caption"
            sx={{ fontWeight: 700, textTransform: "uppercase", letterSpacing: 1, color: "text.secondary" }}
          >
            Ваш заказ
          </Typography>
          <Box sx={{ display: "flex", justifyContent: "space-between" }}>
            <Typography variant="body2" color="text.secondary">
              Товары ({lines.length})
            </Typography>
            <Typography variant="body2" sx={{ fontWeight: 600 }}>
              {formatPrice({ minor_units: subtotal, currency })}
            </Typography>
          </Box>
          <Box sx={{ display: "flex", justifyContent: "space-between" }}>
            <Typography variant="body2" color="text.secondary">
              Доставка
            </Typography>
            <Typography variant="body2" sx={{ fontWeight: 600, color: "success.main" }}>
              Бесплатно
            </Typography>
          </Box>
          <Divider sx={{ my: 0.5 }} />
          <Box sx={{ display: "flex", justifyContent: "space-between", alignItems: "baseline" }}>
            <Typography variant="body1" sx={{ fontWeight: 700 }}>
              Итого
            </Typography>
            <Typography variant="h6" sx={{ fontWeight: 900 }}>
              {formatPrice({ minor_units: subtotal, currency })}
            </Typography>
          </Box>
          <Button
            onClick={confirm}
            disabled={busy}
            loading={busy}
            variant="contained"
            size="large"
            fullWidth
            sx={{ mt: 1 }}
          >
            {busy ? "Подтверждаем заказ…" : "Подтвердить заказ"}
          </Button>
          <Typography variant="caption" color="text.secondary" sx={{ textAlign: "center" }}>
            Сага: резерв склада → оплата → статус на странице заказа.
          </Typography>
          {delivery === "pvz" && address ? (
            <Typography variant="caption" color="text.secondary" sx={{ textAlign: "center" }}>
              ПВЗ: {address}
            </Typography>
          ) : null}
          {delivery === "courier" && address ? (
            <Typography variant="caption" color="text.secondary" sx={{ textAlign: "center" }}>
              Курьер: {address}
            </Typography>
          ) : null}
        </Paper>
      </Box>
    </Box>
  );
}
