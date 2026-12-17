"use client";

// Order history for the signed-in customer. The access token lives in
// localStorage (client-side session), so this page is a client component —
// RSC pages cannot see the browser's token. Empty token → sign-in prompt.

import Link from "next/link";
import { useEffect, useState } from "react";

import { formatPrice } from "@/shared/lib/money";
import type { Money } from "@/shared/lib/money";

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

const STATUS_TONE: Record<string, string> = {
  pending: "bg-amber-50 text-amber-800 ring-amber-200",
  reserved: "bg-sky-50 text-sky-800 ring-sky-200",
  paid: "bg-emerald-50 text-emerald-800 ring-emerald-200",
  cancelled: "bg-slate-100 text-slate-600 ring-slate-200",
  failed: "bg-rose-50 text-rose-800 ring-rose-200",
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
      <div className="mx-auto max-w-xl py-16 text-center">
        <h1 className="text-xl font-bold">Мои заказы</h1>
        <p className="mt-2 text-sm text-slate-500">
          История заказов доступна после входа.
        </p>
        <Link
          href="/login"
          className="mt-4 inline-block rounded-lg bg-[#005bff] px-4 py-2 text-sm font-semibold text-white hover:opacity-90"
        >
          Войти
        </Link>
      </div>
    );
  }

  return (
    <div className="mx-auto max-w-2xl space-y-4">
      <h1 className="text-xl font-bold">Мои заказы</h1>
      {error ? (
        <div className="rounded-lg bg-amber-50 p-4 text-sm text-amber-800 ring-1 ring-amber-200">
          {error}
        </div>
      ) : null}
      {orders === null ? (
        <p className="text-sm text-slate-400">Загрузка…</p>
      ) : orders.length === 0 ? (
        <div className="rounded-xl bg-white p-6 text-center shadow-sm ring-1 ring-slate-100">
          <p className="text-slate-500">Заказов пока нет.</p>
          <Link
            href="/search"
            className="mt-3 inline-block text-sm text-[#005bff] hover:underline"
          >
            Перейти в каталог →
          </Link>
        </div>
      ) : (
        <>
          <ul className="divide-y divide-slate-100 rounded-xl bg-white shadow-sm ring-1 ring-slate-100">
            {orders.map((o) => (
              <li key={o.id} className="px-4 py-3">
                <Link
                  href={`/orders/${o.id}`}
                  className="flex items-center justify-between transition hover:opacity-80"
                >
                  <div>
                    <p className="font-mono text-sm font-medium">
                      {o.id.slice(0, 8)}
                    </p>
                    <span
                      className={`mt-1 inline-block rounded px-2 py-0.5 text-xs font-semibold ring-1 ${
                        STATUS_TONE[o.status] ?? "bg-slate-100 text-slate-600 ring-slate-200"
                      }`}
                    >
                      {STATUS_LABEL[o.status] ?? o.status}
                    </span>
                  </div>
                  <span className="text-sm font-bold">{formatPrice(o.total)}</span>
                </Link>
              </li>
            ))}
          </ul>
          {cursor ? (
            <button
              onClick={() => {
                void load(cursor);
              }}
              disabled={loading}
              className="w-full rounded-lg bg-white py-2.5 text-sm font-medium shadow-sm ring-1 ring-slate-200 hover:shadow-md disabled:opacity-50"
            >
              {loading ? "Загрузка…" : "Показать ещё"}
            </button>
          ) : null}
        </>
      )}
    </div>
  );
}
