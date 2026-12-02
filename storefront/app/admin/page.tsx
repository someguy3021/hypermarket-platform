"use client";

import { useEffect, useState } from "react";

const GATEWAY = process.env.NEXT_PUBLIC_GATEWAY_URL ?? "http://localhost:8090";

type Order = { id: string; status: string; total: { minor_units: number; currency: string }; user_id?: string };
type Notification = { id: string; text: string; created_at: string };

export default function AdminPage() {
  const [orders, setOrders] = useState<Order[] | null>(null);
  const [notifications, setNotifications] = useState<Notification[]>([]);
  const [error, setError] = useState("");

  useEffect(() => {
    const token = localStorage.getItem("hm_access");
    const headers = { Authorization: `Bearer ${token ?? ""}` };
    (async () => {
      try {
        const [ordersRes, notifRes] = await Promise.all([
          fetch(`${GATEWAY}/api/v1/admin/orders?limit=20`, { headers }),
          fetch(`${GATEWAY}/api/v1/admin/notifications?limit=20`, { headers }),
        ]);
        if (ordersRes.status === 403 || ordersRes.status === 401) {
          setError("Нужен вход под администратором (/login).");
          return;
        }
        setOrders((await ordersRes.json()).orders ?? []);
        setNotifications((await notifRes.json()).notifications ?? []);
      } catch {
        setError("Админ-API недоступно");
      }
    })();
  }, []);

  return (
    <div className="space-y-6">
      <h1 className="text-xl font-bold">Админка</h1>
      {error ? (
        <div className="rounded-lg bg-amber-50 p-4 text-sm text-amber-800 ring-1 ring-amber-200">{error}</div>
      ) : null}
      <section>
        <h2 className="mb-2 text-sm font-bold uppercase text-slate-400">Заказы</h2>
        <ul className="divide-y divide-slate-100 rounded-xl bg-white ring-1 ring-slate-100">
          {(orders ?? []).map((o) => (
            <li key={o.id} className="flex items-center justify-between px-4 py-2 text-sm">
              <span className="font-mono text-xs">{o.id.slice(0, 8)}</span>
              <span className="rounded bg-slate-100 px-2 py-0.5 text-xs font-semibold">{o.status}</span>
            </li>
          ))}
          {orders !== null && orders.length === 0 ? (
            <li className="px-4 py-2 text-sm text-slate-400">Пока нет заказов</li>
          ) : null}
        </ul>
      </section>
      <section>
        <h2 className="mb-2 text-sm font-bold uppercase text-slate-400">Нотификации (из Kafka)</h2>
        <ul className="divide-y divide-slate-100 rounded-xl bg-white ring-1 ring-slate-100">
          {notifications.map((n) => (
            <li key={n.id} className="px-4 py-2 text-sm">{n.text}</li>
          ))}
          {notifications.length === 0 ? (
            <li className="px-4 py-2 text-sm text-slate-400">Пока пусто</li>
          ) : null}
        </ul>
      </section>
    </div>
  );
}
