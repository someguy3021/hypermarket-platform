"use client";

import { useEffect, useState } from "react";

const GATEWAY = process.env.NEXT_PUBLIC_GATEWAY_URL ?? "http://localhost:8090";

type Campaign = {
  id: string;
  name: string;
  discount_percent: number;
  skus: string[];
  active: boolean;
};

function headers() {
  return { Authorization: `Bearer ${localStorage.getItem("hm_access") ?? ""}` };
}

export default function CampaignsPage() {
  const [campaigns, setCampaigns] = useState<Campaign[] | null>(null);
  const [error, setError] = useState("");
  const [name, setName] = useState("");
  const [discount, setDiscount] = useState("10");
  const [skus, setSkus] = useState("");

  async function load() {
    const res = await fetch(`${GATEWAY}/api/v1/admin/campaigns`, { headers: headers() });
    if (res.status === 403 || res.status === 401) {
      setError("Нужен вход администратора (/login).");
      return;
    }
    setCampaigns((await res.json()).campaigns ?? []);
  }

  useEffect(() => {
    // Admin data is client-side (bearer token lives in the browser).
    let cancelled = false;
    (async () => {
      try {
        const res = await fetch(`${GATEWAY}/api/v1/admin/campaigns`, { headers: headers() });
        if (res.status === 403 || res.status === 401) {
          if (!cancelled) setError("Нужен вход администратора (/login).");
          return;
        }
        const data = (await res.json()).campaigns ?? [];
        if (!cancelled) setCampaigns(data);
      } catch {
        if (!cancelled) setError("Кампании недоступны");
      }
    })();
    return () => {
      cancelled = true;
    };
  }, []);

  async function create() {
    setError("");
    const res = await fetch(`${GATEWAY}/api/v1/admin/campaigns`, {
      method: "POST",
      headers: { "Content-Type": "application/json", ...headers() },
      body: JSON.stringify({
        name,
        discount_percent: Number(discount),
        skus: skus.split(",").map((s) => s.trim()).filter(Boolean),
      }),
    });
    if (!res.ok) {
      setError(`Создание не удалось (${res.status})`);
      return;
    }
    setName("");
    load();
  }

  async function toggle(c: Campaign) {
    await fetch(`${GATEWAY}/api/v1/admin/campaigns/${c.id}/active`, {
      method: "POST",
      headers: { "Content-Type": "application/json", ...headers() },
      body: JSON.stringify({ active: !c.active }),
    });
    load();
  }

  async function remove(c: Campaign) {
    await fetch(`${GATEWAY}/api/v1/admin/campaigns/${c.id}`, {
      method: "DELETE",
      headers: headers(),
    });
    load();
  }

  return (
    <div className="space-y-5">
      <h1 className="text-xl font-bold">Кампании</h1>
      {error ? (
        <div className="rounded-lg bg-amber-50 p-3 text-sm text-amber-800 ring-1 ring-amber-200">{error}</div>
      ) : null}

      <div className="flex flex-wrap items-center gap-2 rounded-xl bg-white p-3 ring-1 ring-slate-100">
        <input
          className="rounded-lg px-3 py-2 text-sm ring-1 ring-slate-200"
          placeholder="Название"
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
        <input
          className="w-24 rounded-lg px-3 py-2 text-sm ring-1 ring-slate-200"
          placeholder="%"
          value={discount}
          onChange={(e) => setDiscount(e.target.value)}
        />
        <input
          className="min-w-[16rem] flex-1 rounded-lg px-3 py-2 text-sm ring-1 ring-slate-200"
          placeholder="SKU через запятую, напр. HM-AU-005,HM-SP-004"
          value={skus}
          onChange={(e) => setSkus(e.target.value)}
        />
        <button
          onClick={create}
          className="rounded-lg bg-[#005bff] px-4 py-2 text-sm font-semibold text-white hover:opacity-90"
        >
          Создать (неактивной)
        </button>
      </div>

      <ul className="divide-y divide-slate-100 rounded-xl bg-white ring-1 ring-slate-100">
        {(campaigns ?? []).map((c) => (
          <li key={c.id} className="flex items-center justify-between gap-3 px-4 py-3 text-sm">
            <span>
              <b>{c.name}</b> — −{c.discount_percent}% на {c.skus.join(", ")}
            </span>
            <span className="flex items-center gap-2">
              <span
                className={`rounded px-2 py-0.5 text-xs font-semibold ${
                  c.active ? "bg-emerald-100 text-emerald-700" : "bg-slate-100 text-slate-500"
                }`}
              >
                {c.active ? "активна" : "выключена"}
              </span>
              <button onClick={() => toggle(c)} className="text-xs text-[#005bff] hover:underline">
                {c.active ? "выключить" : "включить"}
              </button>
              <button onClick={() => remove(c)} className="text-xs text-red-500 hover:underline">
                удалить
              </button>
            </span>
          </li>
        ))}
        {campaigns !== null && campaigns.length === 0 ? (
          <li className="px-4 py-2 text-sm text-slate-400">Кампаний пока нет</li>
        ) : null}
      </ul>
    </div>
  );
}
