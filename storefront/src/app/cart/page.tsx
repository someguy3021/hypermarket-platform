"use client";

// Cart page: SKU-only cart lines enrich into full product cards through the
// gateway batch lookup; the order summary carries the subtotal and hands
// off to /checkout (delivery + promo live there). Degradation-first: when
// the lookup fails the page still renders bare SKU lines.
import AddIcon from "@mui/icons-material/Add";
import DeleteIcon from "@mui/icons-material/Delete";
import RemoveIcon from "@mui/icons-material/Remove";
import ShoppingBagIcon from "@mui/icons-material/ShoppingBag";
import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Divider from "@mui/material/Divider";
import IconButton from "@mui/material/IconButton";
import List from "@mui/material/List";
import ListItem from "@mui/material/ListItem";
import Paper from "@mui/material/Paper";
import Typography from "@mui/material/Typography";
import Image from "next/image";
import NextLink from "next/link";
import { useCallback, useEffect, useState } from "react";

import { ListSkeleton } from "@/shared/ui/skeletons";
import { EmptyState } from "@/shared/ui/empty-state";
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

/* oxlint-disable react/set-state-in-effect -- fetch-on-mount client
   pages: the setState inside these mount effects is the sanctioned
   client-only data loading pattern for this demo storefront. */
export default function CartPage() {
  const [items, setItems] = useState<CartItem[] | null>(null);
  const [products, setProducts] = useState<Record<string, Product>>({});
  const [error, setError] = useState("");

  // 1. The cart itself. `load` doubles as the post-mutation refetch.
  const load = useCallback(async () => {
    try {
      const res = await fetch(`${BROWSER_GATEWAY_URL}/api/v1/cart`, {
        headers: authHeaders(),
      });
      const data = await res.json();
      setItems(data.items ?? []);
    } catch {
      setError("Корзина недоступна");
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const reload = useCallback(() => {
    void load();
  }, [load]);

  // 2. Enrich the lines into full cards (best effort — bare SKU lines are
  //    a valid degraded render).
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
        if (!res.ok) {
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
        <Box
          sx={{
            display: "grid",
            gridTemplateColumns: { xs: "1fr", md: "1fr 320px" },
            gap: 2.5,
            alignItems: "start",
          }}
        >
          <Paper variant="outlined" sx={{ borderRadius: 3 }}>
            <List sx={{ py: 0 }}>
              {lines.map((l) => {
                const p = l.product;
                return (
                  <ListItem
                    key={l.sku}
                    divider
                    secondaryAction={
                      <Box sx={{ display: "flex", alignItems: "center", gap: 0.5 }}>
                        <IconButton
                          size="small"
                          aria-label={`Убрать одну единицу ${l.sku}`}
                          onClick={async () => {
                            await mutateQty(l.sku, l.quantity - 1);
                            reload();
                          }}
                        >
                          <RemoveIcon fontSize="small" />
                        </IconButton>
                        <Typography variant="body2" sx={{ minWidth: 24, textAlign: "center" }}>
                          {l.quantity}
                        </Typography>
                        <IconButton
                          size="small"
                          aria-label={`Добавить одну единицу ${l.sku}`}
                          onClick={async () => {
                            await mutateQty(l.sku, l.quantity + 1);
                            reload();
                          }}
                        >
                          <AddIcon fontSize="small" />
                        </IconButton>
                        <IconButton
                          size="small"
                          aria-label={`Удалить ${l.sku}`}
                          onClick={async () => {
                            await removeLine(l.sku);
                            reload();
                          }}
                        >
                          <DeleteIcon fontSize="small" color="error" />
                        </IconButton>
                      </Box>
                    }
                  >
                    <Box sx={{ display: "flex", alignItems: "center", gap: 2, minWidth: 0, pr: 14 }}>
                      {p?.image_url ? (
                        <Box
                          sx={{
                            position: "relative",
                            width: 64,
                            height: 64,
                            borderRadius: 2,
                            overflow: "hidden",
                            flexShrink: 0,
                            bgcolor: "background.default",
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
                            flexShrink: 0,
                            display: "flex",
                            alignItems: "center",
                            justifyContent: "center",
                          }}
                        >
                          <ShoppingBagIcon sx={{ color: "text.disabled" }} />
                        </Box>
                      )}
                      <Box sx={{ minWidth: 0 }}>
                        {p ? (
                          <>
                            <Typography
                              component={NextLink}
                              href={`/product/${p.id}`}
                              variant="body2"
                              sx={{
                                fontWeight: 600,
                                color: "text.primary",
                                textDecoration: "none",
                                display: "block",
                              }}
                            >
                              {p.title}
                            </Typography>
                            <Typography variant="caption" color="text.secondary">
                              {formatPrice(p.price)} за шт.
                            </Typography>
                          </>
                        ) : (
                          <Typography variant="body2" sx={{ fontWeight: 500 }}>
                            {l.sku}
                          </Typography>
                        )}
                      </Box>
                    </Box>
                  </ListItem>
                );
              })}
            </List>
          </Paper>

          <Paper
            variant="outlined"
            sx={{ borderRadius: 3, p: 2.5, position: { md: "sticky" }, top: { md: 88 } }}
          >
            <Typography
              variant="caption"
              sx={{ fontWeight: 700, textTransform: "uppercase", letterSpacing: 1, color: "text.secondary" }}
            >
              Итого
            </Typography>
            <Typography variant="h5" sx={{ fontWeight: 900, mt: 0.5 }}>
              {formatPrice({ minor_units: subtotal, currency })}
            </Typography>
            <Divider sx={{ my: 1.5 }} />
            <Typography variant="caption" color="text.secondary">
              Промокод, способ доставки и пункт выдачи — на следующем шаге.
            </Typography>
            <Button
              component={NextLink}
              href="/checkout"
              variant="contained"
              size="large"
              fullWidth
              sx={{ mt: 2 }}
            >
              Оформить заказ
            </Button>
          </Paper>
        </Box>
      )}
    </Box>
  );
}
