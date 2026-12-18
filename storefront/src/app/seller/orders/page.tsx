"use client";

// Seller orders: merchant lines with the FBS-lite shipping lifecycle
// (collecting → collected → shipped). The seller advances one line at a
// time; the buyer sees the status on the order page.
import ReceiptLongIcon from "@mui/icons-material/ReceiptLong";
import Box from "@mui/material/Box";
import Chip from "@mui/material/Chip";
import MenuItem from "@mui/material/MenuItem";
import Paper from "@mui/material/Paper";
import Select from "@mui/material/Select";
import Typography from "@mui/material/Typography";
import { useCallback, useEffect, useState } from "react";

import { authHeaders, sellerGet } from "@/features/seller/ui/useSellerApi";
import { SellerCabinetLayout } from "@/widgets/seller-cabinet";
import { EmptyState } from "@/shared/ui/empty-state";
import { ListSkeleton } from "@/shared/ui/skeletons";
import { formatPrice } from "@/shared/lib/money";

type Line = {
  sku: string;
  title: string;
  quantity: number;
  revenue_minor: number;
  shipping_status: string;
};
type Order = {
  id: string;
  status: string;
  revenue_minor: number;
  currency: string;
  created_at: string;
  lines: Line[];
};

const SHIP_LABEL: Record<string, string> = {
  "": "Собирается",
  collecting: "Собирается",
  collected: "Собран",
  shipped: "Отгружен",
};
const NEXT_STATUS: Record<string, string> = {
  "": "collecting",
  collecting: "collected",
  collected: "shipped",
};

/* oxlint-disable react/set-state-in-effect -- fetch-on-mount client
   pages: the setState inside these mount effects is the sanctioned
   client-only data loading pattern for this demo storefront. */
export default function SellerOrdersPage() {
  const [orders, setOrders] = useState<Order[] | null>(null);
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    try {
      const page = await sellerGet<{ orders: Order[] }>("/api/v1/seller/orders");
      setOrders(page.orders ?? []);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Заказы недоступны");
    }
  }, []);

  useEffect(() => {
    void load();
    // oxlint-disable-next-line react/exhaustive-deps -- initial load only;
    // load is stable and reloads are explicit.
  }, [load]);

  async function advance(orderId: string, sku: string, status: string) {
    const res = await fetch(`/api/v1/seller/orders/${orderId}/lines/${encodeURIComponent(sku)}/shipping`, {
      method: "POST",
      headers: authHeaders("application/json"),
      body: JSON.stringify({ status }),
    });
    if (res.ok) {
      await load();
    } else {
      setError(`Не удалось обновить статус (${res.status})`);
    }
  }

  return (
    <SellerCabinetLayout>
      <Typography variant="h5" component="h1" sx={{ fontWeight: 700, mb: 2.5 }}>
        Заказы
      </Typography>
      {error ? <Paper variant="outlined" sx={{ p: 2, borderRadius: 3, mb: 2 }}>{error}</Paper> : null}
      {orders === null ? (
        <ListSkeleton rows={4} />
      ) : orders.length === 0 ? (
        <EmptyState
          icon={<ReceiptLongIcon sx={{ fontSize: 56 }} />}
          title="Заказов пока нет"
          text="Как только покупатель оформит заказ с вашими товарами, он появится здесь."
        />
      ) : (
        orders.map((o) => (
          <Paper key={o.id} variant="outlined" sx={{ borderRadius: 3, p: 2, mb: 2 }}>
            <Box sx={{ display: "flex", justifyContent: "space-between", alignItems: "baseline", mb: 1 }}>
              <Typography variant="body2" sx={{ fontFamily: "monospace", fontWeight: 600 }}>
                {o.id.slice(0, 8)}
              </Typography>
              <Typography variant="caption" color="text.secondary">
                {new Date(o.created_at).toLocaleDateString("ru-RU", { day: "numeric", month: "short" })}
              </Typography>
            </Box>
            {o.lines.map((l) => (
              <Box
                key={l.sku}
                sx={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 1, py: 1, borderTop: 1, borderColor: "divider", flexWrap: "wrap" }}
              >
                <Typography variant="body2" sx={{ fontWeight: 500, minWidth: 0 }}>
                  {l.title} × {l.quantity}
                </Typography>
                <Box sx={{ display: "flex", alignItems: "center", gap: 1 }}>
                  <Chip size="small" label={SHIP_LABEL[l.shipping_status] ?? "Собирается"} variant="outlined" />
                  {NEXT_STATUS[l.shipping_status] ? (
                    <Select
                      size="small"
                      value={NEXT_STATUS[l.shipping_status]}
                      onChange={(_, v) => void advance(o.id, l.sku, v as string)}
                      displayEmpty
                      sx={{ fontSize: 12 }}
                      renderValue={() => "→ " + (SHIP_LABEL[NEXT_STATUS[l.shipping_status]] ?? "")}
                    >
                      <MenuItem value={NEXT_STATUS[l.shipping_status]}>
                        {SHIP_LABEL[NEXT_STATUS[l.shipping_status]]}
                      </MenuItem>
                    </Select>
                  ) : null}
                  <Typography variant="body2" sx={{ fontWeight: 700 }}>
                    {formatPrice({ minor_units: l.revenue_minor, currency: o.currency })}
                  </Typography>
                </Box>
              </Box>
            ))}
          </Paper>
        ))
      )}
    </SellerCabinetLayout>
  );
}
