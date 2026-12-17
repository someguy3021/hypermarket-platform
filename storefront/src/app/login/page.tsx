"use client";

import { useState } from "react";

import { getSessionId } from "@/shared/lib/session";

const GATEWAY = process.env.NEXT_PUBLIC_GATEWAY_URL ?? "http://localhost:8090";

export default function LoginPage() {
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [mode, setMode] = useState<"login" | "register">("login");
  const [error, setError] = useState("");

  async function submit() {
    setError("");
    try {
      const res = await fetch(`${GATEWAY}/api/v1/auth/${mode}`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ username, password }),
      });
      const body = await res.json();
      if (!res.ok) throw new Error(body.error ?? `HTTP ${res.status}`);
      if (mode === "login") {
        localStorage.setItem("hm_access", body.access_token);
        localStorage.setItem("hm_refresh", body.refresh_token);
        localStorage.setItem("hm_role", body.role);
        // Flow the guest cart into the user's cart right after sign-in.
        await fetch(`${GATEWAY}/api/v1/cart/merge`, {
          method: "POST",
          headers: {
            "Content-Type": "application/json",
            "X-Session-Id": getSessionId(),
            Authorization: `Bearer ${body.access_token}`,
          },
        }).catch(() => undefined);
      } else {
        setError(`Аккаунт создан (${body.user_id.slice(0, 8)}). Теперь войдите.`);
        setMode("login");
        return;
      }
      setError(`Вход выполнен: роль ${body.role}`);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Ошибка");
    }
  }

  return (
    <div className="mx-auto max-w-sm space-y-3">
      <h1 className="text-xl font-bold">
        {mode === "login" ? "Вход" : "Регистрация"}
      </h1>
      <input
        className="w-full rounded-lg px-3 py-2 text-sm ring-1 ring-slate-200"
        placeholder="Имя пользователя"
        value={username}
        onChange={(e) => setUsername(e.target.value)}
      />
      <input
        type="password"
        className="w-full rounded-lg px-3 py-2 text-sm ring-1 ring-slate-200"
        placeholder="Пароль (8+ символов)"
        value={password}
        onChange={(e) => setPassword(e.target.value)}
      />
      <button
        onClick={submit}
        className="w-full rounded-lg bg-[#005bff] py-2 text-sm font-semibold text-white hover:opacity-90"
      >
        {mode === "login" ? "Войти" : "Создать аккаунт"}
      </button>
      <button
        onClick={() => setMode(mode === "login" ? "register" : "login")}
        className="w-full text-xs text-slate-500 hover:underline"
      >
        {mode === "login" ? "Создать новый аккаунт" : "У меня уже есть аккаунт"}
      </button>
      {error ? <p className="text-sm text-slate-600">{error}</p> : null}
    </div>
  );
}
