"use client";

// Seller products: list own cards, create new ones and patch the price
// through the merchant-scoped seller API.
import AddIcon from "@mui/icons-material/Add";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import List from "@mui/material/List";
import ListItem from "@mui/material/ListItem";
import Paper from "@mui/material/Paper";
import TextField from "@mui/material/TextField";
import Typography from "@mui/material/Typography";
import { useCallback, useEffect, useState } from "react";

import { formatPrice } from "@/shared/lib/money";
import { SellerCabinetLayout } from "@/widgets/seller-cabinet";

type SellerProduct = {
  id: string;
  sku: string;
  title: string;
  description: string;
  brand: string;
  category: string;
  price: { minor_units: number; currency: string };
  boost_until?: string;
};

function isBoosted(p: SellerProduct): boolean {
  // The gateway emits boost_until only while the promotion is live.
  return Boolean(p.boost_until);
}

function authHeaders(contentType?: string): Record<string, string> {
  const headers: Record<string, string> = {};
  if (contentType) {
    headers["Content-Type"] = contentType;
  }
  const token = localStorage.getItem("hm_access");
  if (token) {
    headers["Authorization"] = `Bearer ${token}`;
  }
  return headers;
}

/* oxlint-disable react/set-state-in-effect -- fetch-on-mount client
   pages: the setState inside these mount effects is the sanctioned
   client-only data loading pattern for this demo storefront. */
export default function SellerProductsPage() {
  const [products, setProducts] = useState<SellerProduct[] | null>(null);
  const [error, setError] = useState("");
  const [form, setForm] = useState({ sku: "", title: "", description: "", priceRub: "" });
  const [editingPrice, setEditingPrice] = useState<{ id: string; value: string } | null>(null);

  const load = useCallback(async () => {
    try {
      const res = await fetch("/api/v1/seller/products", { headers: authHeaders() });
      if (!res.ok) {
        throw new Error(`gateway ${res.status}`);
      }
      const data = (await res.json()) as { products?: SellerProduct[] };
      setProducts(data.products ?? []);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Товары недоступны");
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  async function create() {
    const minor = Math.round(Number(form.priceRub) * 100);
    if (!form.sku || !form.title || !minor) {
      setError("Заполните SKU, название и цену");
      return;
    }
    const res = await fetch("/api/v1/seller/products", {
      method: "POST",
      headers: authHeaders("application/json"),
      body: JSON.stringify({
        sku: form.sku,
        title: form.title,
        description: form.description,
        price_minor: minor,
        currency: "RUB",
      }),
    });
    if (!res.ok) {
      const b = (await res.json().catch(() => ({}))) as { error?: string };
      setError(b.error ?? `gateway ${res.status}`);
      return;
    }
    setError("");
    setForm({ sku: "", title: "", description: "", priceRub: "" });
    await load();
  }

  async function boost(id: string) {
    const res = await fetch(`/api/v1/seller/products/${id}/boost`, {
      method: "POST",
      headers: authHeaders("application/json"),
      body: JSON.stringify({ days: 7 }),
    });
    if (!res.ok) {
      setError(`Не удалось включить продвижение (${res.status})`);
      return;
    }
    setError("");
    await load();
  }

  async function patchPrice(id: string, rub: string) {
    const minor = Math.round(Number(rub) * 100);
    if (!minor) {
      return;
    }
    const res = await fetch(`/api/v1/seller/products/${id}`, {
      method: "PATCH",
      headers: authHeaders("application/json"),
      body: JSON.stringify({ price_minor: minor }),
    });
    if (res.ok) {
      await load();
    }
    setEditingPrice(null);
  }

  return (
    <SellerCabinetLayout>
      <Typography variant="h5" component="h1" sx={{ fontWeight: 700, mb: 2.5 }}>
        Товары
      </Typography>
      {error ? (
        <Paper variant="outlined" sx={{ p: 2, borderRadius: 3, mb: 2, borderColor: "error.main" }}>
          <Typography variant="body2" color="error">{error}</Typography>
        </Paper>
      ) : null}

      <Paper variant="outlined" sx={{ borderRadius: 3, p: 2.5, mb: 2.5 }}>
        <Typography variant="subtitle2" sx={{ mb: 1.5, fontWeight: 700 }}>
          Новая карточка
        </Typography>
        <Box sx={{ display: "flex", flexWrap: "wrap", gap: 1.5 }}>
          <TextField size="small" label="SKU" value={form.sku} onChange={(e) => setForm({ ...form, sku: e.target.value })} sx={{ width: 150 }} />
          <TextField size="small" label="Название" value={form.title} onChange={(e) => setForm({ ...form, title: e.target.value })} sx={{ minWidth: 220, flexGrow: 1 }} />
          <TextField size="small" label="Цена, ₽" value={form.priceRub} onChange={(e) => setForm({ ...form, priceRub: e.target.value })} sx={{ width: 120 }} />
          <Button variant="contained" startIcon={<AddIcon />} onClick={create}>
            Создать
          </Button>
        </Box>
        <TextField
          size="small"
          label="Описание (необязательно)"
          fullWidth
          multiline
          rows={2}
          value={form.description}
          onChange={(e) => setForm({ ...form, description: e.target.value })}
          sx={{ mt: 1.5 }}
        />
      </Paper>

      <Paper variant="outlined" sx={{ borderRadius: 3 }}>
        <List sx={{ py: 0 }}>
          {(products ?? []).map((p) => (
            <ListItem
              key={p.id}
              divider
              secondaryAction={
                <Button size="small" variant={isBoosted(p) ? "text" : "outlined"} onClick={() => void boost(p.id)}>
                  {isBoosted(p) ? "В топе ✓" : "В топ на 7 дней"}
                </Button>
              }
            >
              <Box sx={{ minWidth: 0, flexGrow: 1 }}>
                <Typography variant="body2" sx={{ fontWeight: 600 }}>
                  {p.title}
                </Typography>
                <Typography variant="caption" color="text.secondary">
                  {p.sku} · {formatPrice(p.price)}
                  {isBoosted(p) ? ` · продвижение до ${new Date(p.boost_until as string).toLocaleDateString("ru-RU")}` : ""}
                </Typography>
              </Box>
            </ListItem>
          ))}
          {products !== null && products.length === 0 ? (
            <ListItem>
              <Typography variant="body2" color="text.secondary">Товаров пока нет</Typography>
            </ListItem>
          ) : null}
        </List>
      </Paper>

      {editingPrice ? (
        <Paper sx={{ p: 2.5, borderRadius: 3, position: "fixed", zIndex: 1200, top: "50%", left: "50%", transform: "translate(-50%, -50%)", width: 320 }}>
          <Typography variant="subtitle1" sx={{ fontWeight: 700, mb: 1.5 }}>
            Новая цена, ₽
          </Typography>
          <TextField
            size="small"
            fullWidth
            value={editingPrice.value}
            onChange={(e) => setEditingPrice({ ...editingPrice, value: e.target.value })}
            sx={{ mb: 2 }}
          />
          <Box sx={{ display: "flex", gap: 1 }}>
            <Button
              fullWidth
              variant="contained"
              onClick={async () => {
                await patchPrice(editingPrice.id, editingPrice.value);
              }}
            >
              Сохранить
            </Button>
            <Button fullWidth variant="text" onClick={() => setEditingPrice(null)}>
              Отмена
            </Button>
          </Box>
        </Paper>
      ) : null}
    </SellerCabinetLayout>
  );
}
