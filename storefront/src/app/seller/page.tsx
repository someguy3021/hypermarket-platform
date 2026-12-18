"use client";

// Seller dashboard: merchant identity, 30-day stats and top products.
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Divider from "@mui/material/Divider";
import Grid from "@mui/material/Grid";
import Paper from "@mui/material/Paper";
import Typography from "@mui/material/Typography";
import NextLink from "next/link";
import { useEffect, useState } from "react";

import { sellerGet } from "@/features/seller/ui/useSellerApi";
import { SellerCabinetLayout } from "@/widgets/seller-cabinet";

type Merchant = { id: string; title: string; description: string };
type Stats = {
  paid_orders: number;
  revenue_minor: number;
  currency: string;
  top: { sku: string; title: string; qty: number; revenue_minor: number }[];
};
const fmt = (minor: number, cur: string) =>
  new Intl.NumberFormat("ru-RU", { style: "currency", currency: cur || "RUB", maximumFractionDigits: 0 }).format(minor / 100);

export default function SellerDashboardPage() {
  const [merchant, setMerchant] = useState<Merchant | null>(null);
  const [stats, setStats] = useState<Stats | null>(null);
  const [error, setError] = useState("");

  useEffect(() => {
    (async () => {
      try {
        setMerchant(await sellerGet<Merchant>("/api/v1/seller/merchant"));
        setStats(await sellerGet<Stats>("/api/v1/seller/stats"));
        // Orders live on /seller/orders; the dashboard keeps the rollup only.

      } catch (e) {
        setError(e instanceof Error ? e.message : "Кабинет недоступен");
      }
    })();
  }, []);

  return (
    <SellerCabinetLayout>
      <Typography variant="h5" component="h1" sx={{ fontWeight: 700, mb: 2.5 }}>
        Дашборд
      </Typography>
      {error ? <Paper variant="outlined" sx={{ p: 3, borderRadius: 3 }}>{error}</Paper> : null}
      {merchant ? (
        <Paper variant="outlined" sx={{ borderRadius: 3, p: 2.5, mb: 2.5 }}>
          <Typography variant="caption" sx={{ fontWeight: 700, textTransform: "uppercase", letterSpacing: 1, color: "text.secondary" }}>
            Магазин
          </Typography>
          <Typography variant="h6" sx={{ fontWeight: 700 }}>
            {merchant.title}
          </Typography>
          {merchant.description ? (
            <Typography variant="body2" color="text.secondary">{merchant.description}</Typography>
          ) : null}
        </Paper>
      ) : null}
      {stats ? (
        <Grid container spacing={2} sx={{ mb: 2.5 }}>
          <Grid size={{ xs: 12, sm: 6 }}>
            <Paper variant="outlined" sx={{ borderRadius: 3, p: 2.5 }}>
              <Typography variant="caption" sx={{ fontWeight: 700, textTransform: "uppercase", letterSpacing: 1, color: "text.secondary" }}>
                Оплаченные заказы (30 дней)
              </Typography>
              <Typography variant="h4" sx={{ fontWeight: 900, mt: 0.5 }}>
                {stats.paid_orders}
              </Typography>
            </Paper>
          </Grid>
          <Grid size={{ xs: 12, sm: 6 }}>
            <Paper variant="outlined" sx={{ borderRadius: 3, p: 2.5 }}>
              <Typography variant="caption" sx={{ fontWeight: 700, textTransform: "uppercase", letterSpacing: 1, color: "text.secondary" }}>
                Выручка (30 дней)
              </Typography>
              <Typography variant="h4" sx={{ fontWeight: 900, mt: 0.5, color: "success.main" }}>
                {fmt(stats.revenue_minor, stats.currency)}
              </Typography>
            </Paper>
          </Grid>
        </Grid>
      ) : null}
      {stats && stats.top.length > 0 ? (
        <Paper variant="outlined" sx={{ borderRadius: 3, p: 2.5, mb: 2.5 }}>
          <Typography variant="caption" sx={{ fontWeight: 700, textTransform: "uppercase", letterSpacing: 1, color: "text.secondary" }}>
            Топ товаров
          </Typography>
          <Box sx={{ mt: 1 }}>
            {stats.top.map((t, i) => (
              <Box key={t.sku} sx={{ display: "flex", justifyContent: "space-between", py: 0.75 }}>
                <Typography variant="body2">
                  {i + 1}. {t.title} — {t.qty} шт.
                </Typography>
                <Typography variant="body2" sx={{ fontWeight: 700 }}>
                  {fmt(t.revenue_minor, stats.currency)}
                </Typography>
              </Box>
            ))}
          </Box>
          <Divider sx={{ my: 1.5 }} />
          <Button component={NextLink} href="/seller/orders" variant="text" size="small">
            Все заказы →
          </Button>
        </Paper>
      ) : null}
    </SellerCabinetLayout>
  );
}
