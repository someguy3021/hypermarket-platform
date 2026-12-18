// Order status page (RSC): one order with its saga state — pending →
// reserved → paid / cancelled / failed — line items and total. The gateway
// 404s unknown ids; gateway trouble degrades gracefully.

import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Chip from "@mui/material/Chip";
import Divider from "@mui/material/Divider";
import List from "@mui/material/List";
import ListItem from "@mui/material/ListItem";
import ListItemText from "@mui/material/ListItemText";
import Paper from "@mui/material/Paper";
import Step from "@mui/material/Step";
import StepLabel from "@mui/material/StepLabel";
import Stepper from "@mui/material/Stepper";
import Typography from "@mui/material/Typography";
import NextLink from "next/link";
import { OrderActions } from "@/app/orders/[id]/OrderActions";
import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { formatPrice } from "@/shared/lib/money";
import type { Money } from "@/shared/lib/money";

const GATEWAY_BASE_URL = process.env.GATEWAY_BASE_URL ?? "http://localhost:8080";

type OrderItem = {
  sku: string;
  title: string;
  quantity: number;
  unit_price: Money;
  shipping_status?: string;
};

// FBS line statuses the seller cabinet can advance (ru labels for the buyer).
const SHIPPING_LABELS: Record<string, { label: string; color: "info" | "warning" | "success" }> = {
  pending: { label: "Ожидает сборки", color: "info" },
  collecting: { label: "Собирается", color: "warning" },
  collected: { label: "Собран", color: "warning" },
  shipped: { label: "Отгружен", color: "success" },
};
type Order = {
  id: string;
  status: string;
  items: OrderItem[];
  total: Money;
  failure_reason?: string;
  insufficient?: { sku: string; requested: number; available: number }[];
  payment_tx_id?: string;
  delivery_method?: string;
  address?: string;
  promo_code?: string;
  discount_minor?: number;
};

async function fetchOrder(id: string): Promise<Order | null | undefined> {
  const res = await fetch(`${GATEWAY_BASE_URL}/api/v1/orders/${id}`, {
    // The saga mutates status asynchronously; never cache a snapshot.
    cache: "no-store",
  });
  if (res.status === 404) {
    return undefined;
  }
  if (!res.ok) {
    return null;
  }
  return (await res.json()) as Order;
}

// Saga steps shown as a progress rail; the order passes them in order.
const STEPS = ["Обработка", "Резерв", "Оплата"] as const;
const STEP_STATUS = ["pending", "reserved", "paid"] as const;

function statusChip(status: string): { label: string; color: "warning" | "info" | "success" | "error" | "default" } {
  switch (status) {
    case "pending":
      return { label: "В обработке", color: "warning" };
    case "reserved":
      return { label: "Товар зарезервирован", color: "info" };
    case "paid":
      return { label: "Оплачен", color: "success" };
    case "cancelled":
      return { label: "Отменён", color: "default" };
    case "failed":
      return { label: "Не удалось оформить", color: "error" };
    default:
      return { label: status, color: "default" };
  }
}

export async function generateMetadata({
  params,
}: {
  params: Promise<{ id: string }>;
}): Promise<Metadata> {
  const { id } = await params;
  return { title: `Заказ ${id.slice(0, 8)} — Hypermarket` };
}

export default async function OrderPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;
  const order = await fetchOrder(id).catch(() => null);

  if (order === undefined) {
    notFound();
  }
  if (!order) {
    return (
      <Box sx={{ maxWidth: 640, mx: "auto", py: 6 }}>
        <Alert severity="warning">
          Сервис заказов сейчас недоступен — попробуйте обновить страницу позже.
        </Alert>
      </Box>
    );
  }

  const meta = statusChip(order.status);
  const stepIndex = STEP_STATUS.indexOf(order.status as (typeof STEP_STATUS)[number]);

  return (
    <Box sx={{ display: "flex", flexDirection: "column", gap: 3, maxWidth: 720, mx: "auto" }}>
      <Box>
        <Typography variant="h5" component="h1" sx={{ fontWeight: 700 }}>
          Заказ <Box component="span" sx={{ fontFamily: "monospace" }}>{order.id.slice(0, 8)}</Box>
        </Typography>
        <Chip label={meta.label} color={meta.color} sx={{ mt: 1 }} />
      </Box>

      {order.status === "pending" || order.status === "reserved" ? (
        <Stepper activeStep={stepIndex === -1 ? 0 : stepIndex} alternativeLabel>
          {STEPS.map((label) => (
            <Step key={label}>
              <StepLabel>{label}</StepLabel>
            </Step>
          ))}
        </Stepper>
      ) : null}

      {order.failure_reason ? (
        <Alert severity="error">Причина: {order.failure_reason}</Alert>
      ) : null}
      {order.insufficient && order.insufficient.length > 0 ? (
        <Alert severity="warning">
          Не хватило товара:
          <Box component="ul" sx={{ mt: 0.5, pl: 2.5 }}>
            {order.insufficient.map((i) => (
              <Box component="li" key={i.sku}>
                {i.sku}: запросили {i.requested}, было {i.available}
              </Box>
            ))}
          </Box>
        </Alert>
      ) : null}

      <Paper variant="outlined" sx={{ borderRadius: 3, p: 3 }}>
        <Typography
          variant="caption"
          sx={{ fontWeight: 700, textTransform: "uppercase", letterSpacing: 1, color: "text.secondary" }}
        >
          Доставка
        </Typography>
        <Typography variant="body2" sx={{ mt: 0.5 }}>
          {order.delivery_method === "pvz" ? "Пункт выдачи" : "Курьер до двери"}
          {order.address ? ` — ${order.address}` : ""}
        </Typography>
        <Divider sx={{ my: 2 }} />
        <Typography
          variant="caption"
          sx={{ fontWeight: 700, textTransform: "uppercase", letterSpacing: 1, color: "text.secondary" }}
        >
          Состав заказа
        </Typography>
        <List sx={{ mt: 1, py: 0 }}>
          {order.items.map((it) => (
            <ListItem
              key={it.sku}
              disableGutters
              divider
              secondaryAction={
                <Typography variant="body2" sx={{ fontWeight: 600 }}>
                  {formatPrice({
                    minor_units: it.unit_price.minor_units * it.quantity,
                    currency: it.unit_price.currency,
                  })}
                </Typography>
              }
            >
              <ListItemText
                primary={
                  <Box sx={{ display: "flex", alignItems: "center", gap: 1, flexWrap: "wrap" }}>
                    <span>{it.title}</span>
                    {it.shipping_status && SHIPPING_LABELS[it.shipping_status] ? (
                      <Chip
                        size="small"
                        label={SHIPPING_LABELS[it.shipping_status].label}
                        color={SHIPPING_LABELS[it.shipping_status].color}
                        variant="outlined"
                      />
                    ) : null}
                  </Box>
                }
                secondary={`${it.sku} × ${it.quantity}`}
                slotProps={{ primary: { variant: "body2", sx: { fontWeight: 500 } } }}
              />
            </ListItem>
          ))}
        </List>
        {order.discount_minor && order.discount_minor > 0 ? (
          <>
            <Divider sx={{ my: 2 }} />
            <Box sx={{ display: "flex", alignItems: "center", justifyContent: "space-between" }}>
              <Typography variant="body2" color="text.secondary">
                Промокод {order.promo_code}
              </Typography>
              <Typography variant="body2" sx={{ fontWeight: 600, color: "error.main" }}>
                −{formatPrice({
                  minor_units: order.discount_minor,
                  currency: order.total.currency,
                })}
              </Typography>
            </Box>
          </>
        ) : null}
        <Divider sx={{ my: 2 }} />
        <Box sx={{ display: "flex", alignItems: "center", justifyContent: "space-between" }}>
          <Typography variant="body1" sx={{ fontWeight: 700 }}>
            Итого
          </Typography>
          <Typography variant="h6" sx={{ fontWeight: 900 }}>
            {formatPrice(order.total)}
          </Typography>
        </Box>
        {order.payment_tx_id ? (
          <Typography variant="caption" color="text.disabled" sx={{ mt: 0.5, display: "block" }}>
            Платёж: {order.payment_tx_id}
          </Typography>
        ) : null}
      </Paper>

      <OrderActions
        id={order.id}
        status={order.status}
        items={order.items.map((it) => ({ sku: it.sku, quantity: it.quantity }))}
      />
      <Button component={NextLink} href="/" color="inherit" sx={{ alignSelf: "flex-start" }}>
        ← Продолжить покупки
      </Button>
    </Box>
  );
}
