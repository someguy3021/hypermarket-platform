// Order status page (RSC): one order with its saga state — pending →
// reserved → paid / cancelled / failed — line items and total. The gateway
// 404s unknown ids; gateway trouble degrades gracefully.

import Link from "next/link";
import type { Metadata } from "next";

import { formatPrice } from "@/lib/money";
import type { Money } from "@/lib/api";

const GATEWAY_BASE_URL = process.env.GATEWAY_BASE_URL ?? "http://localhost:8080";

type OrderItem = { sku: string; title: string; quantity: number; unit_price: Money };
type Order = {
  id: string;
  status: string;
  items: OrderItem[];
  total: Money;
  failure_reason?: string;
  insufficient?: { sku: string; requested: number; available: number }[];
  payment_tx_id?: string;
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
const STEPS = ["pending", "reserved", "paid"] as const;

function statusMeta(status: string): { label: string; tone: string } {
  switch (status) {
    case "pending":
      return { label: "В обработке", tone: "bg-amber-50 text-amber-800 ring-amber-200" };
    case "reserved":
      return { label: "Товар зарезервирован", tone: "bg-sky-50 text-sky-800 ring-sky-200" };
    case "paid":
      return { label: "Оплачен", tone: "bg-emerald-50 text-emerald-800 ring-emerald-200" };
    case "cancelled":
      return { label: "Отменён", tone: "bg-slate-100 text-slate-600 ring-slate-200" };
    case "failed":
      return { label: "Не удалось оформить", tone: "bg-rose-50 text-rose-800 ring-rose-200" };
    default:
      return { label: status, tone: "bg-slate-100 text-slate-600 ring-slate-200" };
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
    return (
      <div className="mx-auto max-w-xl py-16 text-center">
        <h1 className="text-xl font-bold">Заказ не найден</h1>
        <p className="mt-2 text-sm text-slate-500">
          Проверьте ссылку — номер заказа выглядит как UUID.
        </p>
        <Link href="/" className="mt-4 inline-block text-sm text-[#005bff] hover:underline">
          ← На главную
        </Link>
      </div>
    );
  }
  if (!order) {
    return (
      <div className="mx-auto max-w-xl py-16">
        <div className="rounded-xl bg-amber-50 p-4 text-sm text-amber-800 ring-1 ring-amber-200">
          Сервис заказов сейчас недоступен — попробуйте обновить страницу позже.
        </div>
      </div>
    );
  }

  const meta = statusMeta(order.status);
  const stepIndex = STEPS.indexOf(order.status as (typeof STEPS)[number]);

  return (
    <div className="mx-auto max-w-2xl space-y-6">
      <header className="space-y-2">
        <h1 className="text-xl font-bold">
          Заказ <span className="font-mono">{order.id.slice(0, 8)}</span>
        </h1>
        <span className={`inline-block rounded-lg px-3 py-1 text-sm font-semibold ring-1 ${meta.tone}`}>
          {meta.label}
        </span>
      </header>

      {(order.status === "pending" || order.status === "reserved") && (
        <ol className="flex items-center gap-2 text-xs text-slate-500">
          {STEPS.map((step, i) => (
            <li
              key={step}
              className={`flex-1 rounded-full px-3 py-1.5 text-center ring-1 ${
                i <= stepIndex
                  ? "bg-[#005bff]/10 font-semibold text-[#005bff] ring-[#005bff]/30"
                  : "bg-slate-50 ring-slate-200"
              }`}
            >
              {step === "pending" ? "Обработка" : step === "reserved" ? "Резерв" : "Оплата"}
            </li>
          ))}
        </ol>
      )}

      {order.failure_reason ? (
        <div className="rounded-xl bg-rose-50 p-4 text-sm text-rose-800 ring-1 ring-rose-200">
          Причина: {order.failure_reason}
        </div>
      ) : null}
      {order.insufficient && order.insufficient.length > 0 ? (
        <div className="rounded-xl bg-amber-50 p-4 text-sm text-amber-800 ring-1 ring-amber-200">
          Не хватило товара:
          <ul className="mt-1 list-inside list-disc">
            {order.insufficient.map((i) => (
              <li key={i.sku}>
                {i.sku}: запросили {i.requested}, было {i.available}
              </li>
            ))}
          </ul>
        </div>
      ) : null}

      <section className="rounded-xl bg-white p-4 shadow-sm ring-1 ring-slate-100">
        <h2 className="mb-2 text-sm font-semibold uppercase tracking-wide text-slate-400">
          Состав заказа
        </h2>
        <ul className="divide-y divide-slate-100">
          {order.items.map((it) => (
            <li key={it.sku} className="flex items-center justify-between py-2.5">
              <div>
                <p className="text-sm font-medium">{it.title}</p>
                <p className="text-xs text-slate-400">
                  {it.sku} × {it.quantity}
                </p>
              </div>
              <span className="text-sm font-semibold">
                {formatPrice({
                  minor_units: it.unit_price.minor_units * it.quantity,
                  currency: it.unit_price.currency,
                })}
              </span>
            </li>
          ))}
        </ul>
        <p className="mt-3 flex items-center justify-between border-t border-slate-100 pt-3 text-base font-bold">
          Итого
          <span>{formatPrice(order.total)}</span>
        </p>
        {order.payment_tx_id ? (
          <p className="mt-1 text-xs text-slate-400">Платёж: {order.payment_tx_id}</p>
        ) : null}
      </section>

      <Link href="/" className="inline-block text-sm text-[#005bff] hover:underline">
        ← Продолжить покупки
      </Link>
    </div>
  );
}
