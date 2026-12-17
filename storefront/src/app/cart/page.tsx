"use client";

import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";

import { getSessionId } from "@/shared/lib/session";

const BROWSER_GATEWAY_URL =
  process.env.NEXT_PUBLIC_GATEWAY_URL ?? "http://localhost:8090";

type CartItem = { sku: string; quantity: number };
type Order = { id: string };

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

export default function CartPage() {
  const router = useRouter();
  const [items, setItems] = useState<CartItem[] | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    // Client-side cart fetch: the session/bearer headers live in the
    // browser, so this cannot be an RSC fetch.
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
          setError("Корзина недоступна");
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, []);

  async function checkout() {
    setBusy(true);
    setError("");
    try {
      const res = await fetch(`${BROWSER_GATEWAY_URL}/api/v1/orders`, {
        method: "POST",
        headers: authHeaders("application/json"),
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
      await fetch(`${BROWSER_GATEWAY_URL}/api/v1/cart`, {
        method: "DELETE",
        headers: authHeaders(),
      });
      setItems([]);
      // The order page renders the saga status; it polls nothing — refresh
      // shows the settled state (paid) once the saga lands.
      router.push(`/orders/${order.id}`);
    } catch (e) {
      setError(e instanceof Error ? e.message : "checkout failed");
    } finally {
      setBusy(false);
    }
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
