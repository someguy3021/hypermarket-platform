"use client";

import Link from "next/link";
import { useEffect, useState } from "react";

import { getSessionId } from "@/lib/session";
import { formatPrice } from "@/lib/money";
import type { Money } from "@/lib/api";

const BROWSER_GATEWAY_URL =
  process.env.NEXT_PUBLIC_GATEWAY_URL ?? "http://localhost:8090";

type CartItem = { sku: string; quantity: number };
type Order = { id: string; status: string; total: Money };

export default function CartPage() {
  const [items, setItems] = useState<CartItem[] | null>(null);
  const [order, setOrder] = useState<Order | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  async function load() {
    const res = await fetch(`${BROWSER_GATEWAY_URL}/api/v1/cart`, {
      headers: { "X-Session-Id": getSessionId() },
    });
    const data = await res.json();
    setItems(data.items ?? []);
  }

  useEffect(() => {
    load().catch(() => setError("Корзина недоступна"));
  }, []);

  async function checkout() {
    setBusy(true);
    setError("");
    try {
      const res = await fetch(`${BROWSER_GATEWAY_URL}/api/v1/orders`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "X-Session-Id": getSessionId(),
        },
        body: JSON.stringify({
          idempotency_key: getSessionId() + "-" + Date.now(),
          items: items,
        }),
      });
      if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        throw new Error(body.error ?? `gateway ${res.status}`);
      }
      const order: Order = await res.json();
      setOrder(order);
      await fetch(`${BROWSER_GATEWAY_URL}/api/v1/cart`, {
        method: "DELETE",
        headers: { "X-Session-Id": getSessionId() },
      });
      setItems([]);
    } catch (e) {
      setError(e instanceof Error ? e.message : "checkout failed");
    } finally {
      setBusy(false);
    }
  }

  if (order) {
    return (
      <div className="space-y-3">
        <h1 className="text-xl font-bold">Заказ оформлен</h1>
        <div className="rounded-lg bg-emerald-50 p-4 text-sm text-emerald-800 ring-1 ring-emerald-200">
          Заказ <b>{order.id.slice(0, 8)}</b>: статус{" "}
          <b>{order.status}</b>, к оплате {formatPrice(order.total)}.
          Оплата прошла через сагу: резерв → платеж → событие в Kafka.
        </div>
        <Link href="/" className="text-sm text-[#005bff] hover:underline">
          ← Продолжить покупки
        </Link>
      </div>
    );
  }

  return (
    <div className="space-y-4">
      <h1 className="text-xl font-bold">Корзина</h1>
      {error ? (
        <div className="rounded-lg bg-amber-50 p-4 text-sm text-amber-800 ring-1 ring-amber-200">
          {error}
        </div>
      ) : null}
      {items === null ? (
        <p className="text-sm text-slate-400">Загрузка…</p>
      ) : items.length === 0 ? (
        <p className="text-sm text-slate-500">
          Пусто. Добавьте что-нибудь из каталога.
        </p>
      ) : (
        <>
          <ul className="divide-y divide-slate-100 rounded-xl bg-white ring-1 ring-slate-100">
            {items.map((it) => (
              <li key={it.sku} className="flex items-center justify-between px-4 py-3">
                <span className="text-sm font-medium">{it.sku}</span>
                <span className="text-sm text-slate-500">× {it.quantity}</span>
              </li>
            ))}
          </ul>
          <button
            onClick={checkout}
            disabled={busy}
            className="w-full rounded-lg bg-[#005bff] py-3 text-sm font-bold text-white hover:opacity-90 disabled:opacity-50"
          >
            {busy ? "Оформляем заказ (сага: резерв → оплата)…" : "Оформить заказ"}
          </button>
        </>
      )}
    </div>
  );
}
