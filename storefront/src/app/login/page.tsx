"use client";

import Alert from "@mui/material/Alert";
import Button from "@mui/material/Button";
import Card from "@mui/material/Card";
import CardContent from "@mui/material/CardContent";
import TextField from "@mui/material/TextField";
import Typography from "@mui/material/Typography";
import { useState } from "react";

import { useToast } from "@/shared/ui/toast";
import { getSessionId } from "@/shared/lib/session";

const GATEWAY = process.env.NEXT_PUBLIC_GATEWAY_URL ?? "http://localhost:8090";

export default function LoginPage() {
  const toast = useToast();
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [mode, setMode] = useState<"login" | "register">("login");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  async function submit() {
    setError("");
    setBusy(true);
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
        toast(`Вход выполнен: роль ${body.role}`);
      } else {
        setError(`Аккаунт создан (${body.user_id.slice(0, 8)}). Теперь войдите.`);
        setMode("login");
        return;
      }
      // The snackbar toast is the single "Вход выполнен" surface (the
      // inline Alert stays for the register-created notice and errors).
    } catch (e) {
      const msg = e instanceof Error ? e.message : "Ошибка";
      setError(msg);
      toast(msg, "error");
    } finally {
      setBusy(false);
    }
  }

  return (
    <Card sx={{ maxWidth: 420, mx: "auto", mt: { xs: 0, md: 4 } }}>
      <CardContent sx={{ p: { xs: 2, md: 4 }, display: "flex", flexDirection: "column", gap: 2 }}>
        <Typography variant="h5" component="h1" sx={{ fontWeight: 700 }}>
          {mode === "login" ? "Вход" : "Регистрация"}
        </Typography>
        <TextField
          label="Имя пользователя"
          placeholder="Имя пользователя"
          fullWidth
          value={username}
          onChange={(e) => setUsername(e.target.value)}
        />
        <TextField
          type="password"
          label="Пароль"
          placeholder="Пароль (8+ символов)"
          fullWidth
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Enter") void submit();
          }}
        />
        <Button
          onClick={submit}
          variant="contained"
          size="large"
          fullWidth
          loading={busy}
        >
          {mode === "login" ? "Войти" : "Создать аккаунт"}
        </Button>
        <Button fullWidth size="small" color="inherit" onClick={() => setMode(mode === "login" ? "register" : "login")}>
          {mode === "login" ? "Создать новый аккаунт" : "У меня уже есть аккаунт"}
        </Button>
        {error ? <Alert severity={error.startsWith("Вход выполнен") ? "success" : "warning"}>{error}</Alert> : null}
      </CardContent>
    </Card>
  );
}
