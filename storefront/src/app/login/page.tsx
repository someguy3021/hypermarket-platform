"use client";

import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Card from "@mui/material/Card";
import CardContent from "@mui/material/CardContent";
import TextField from "@mui/material/TextField";
import Typography from "@mui/material/Typography";
import StorefrontIcon from "@mui/icons-material/Storefront";
import LocalShippingIcon from "@mui/icons-material/LocalShipping";
import VerifiedUserIcon from "@mui/icons-material/VerifiedUser";
import SupportAgentIcon from "@mui/icons-material/SupportAgent";
import { useState } from "react";

import { useToast } from "@/shared/ui/toast";
import { getSessionId } from "@/shared/lib/session";

const GATEWAY = process.env.NEXT_PUBLIC_GATEWAY_URL ?? "http://localhost:8090";

const PERKS = [
  { icon: LocalShippingIcon, title: "Быстрая доставка", text: "Курьером или в 7 пунктов выдачи" },
  { icon: VerifiedUserIcon, title: "Гарантия качества", text: "Возврат 14 дней без вопросов" },
  { icon: SupportAgentIcon, title: "Живой консультант", text: "AI-чат поможет собрать заказ" },
];

export default function LoginPage() {
  const toast = useToast();
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [mode, setMode] = useState<"login" | "register">("login");
  const [role, setRole] = useState<"buyer" | "seller">("buyer");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  async function submit() {
    setError("");
    setBusy(true);
    try {
      const res = await fetch(`${GATEWAY}/api/v1/auth/${mode}`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ username, password, role: mode === "register" ? role : undefined }),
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
    } catch (e) {
      const msg = e instanceof Error ? e.message : "Ошибка";
      setError(msg);
      toast(msg, "error");
    } finally {
      setBusy(false);
    }
  }

  return (
    <Box
      sx={{
        display: "grid",
        gridTemplateColumns: { xs: "1fr", md: "1fr 1fr" },
        gap: { xs: 3, md: 6 },
        alignItems: "center",
        maxWidth: 960,
        mx: "auto",
        minHeight: { md: 520 },
        py: { xs: 0, md: 4 },
      }}
    >
      {/* Brand panel (desktop only) */}
      <Box
        sx={{
          display: { xs: "none", md: "flex" },
          flexDirection: "column",
          gap: 3,
          borderRadius: 5,
          p: 5,
          height: "100%",
          justifyContent: "center",
          background: "linear-gradient(135deg, #005bff 0%, #003ecc 60%, #002b8f 100%)",
          color: "#fff",
        }}
      >
        <Box sx={{ display: "flex", alignItems: "center", gap: 1.5 }}>
          <StorefrontIcon sx={{ fontSize: 40 }} />
          <Typography variant="h4" sx={{ fontWeight: 900, letterSpacing: -0.5 }}>
            Hypermarket
          </Typography>
        </Box>
        <Typography variant="body1" sx={{ opacity: 0.9, maxWidth: 380 }}>
          Один аккаунт — история заказов, персональные акции и корзина,
          которая следует за тобой с любого устройства.
        </Typography>
        <Box sx={{ display: "flex", flexDirection: "column", gap: 2, mt: 1 }}>
          {PERKS.map((p) => (
            <Box key={p.title} sx={{ display: "flex", gap: 1.5, alignItems: "flex-start" }}>
              <Box
                sx={{
                  bgcolor: "rgba(255,255,255,0.15)",
                  borderRadius: 2,
                  p: 1,
                  display: "flex",
                }}
              >
                <p.icon fontSize="small" />
              </Box>
              <Box>
                <Typography variant="body2" sx={{ fontWeight: 700 }}>
                  {p.title}
                </Typography>
                <Typography variant="caption" sx={{ opacity: 0.85 }}>
                  {p.text}
                </Typography>
              </Box>
            </Box>
          ))}
        </Box>
      </Box>

      {/* Form */}
      <Card sx={{ borderRadius: 4 }}>
        <CardContent sx={{ p: { xs: 2.5, md: 4 }, display: "flex", flexDirection: "column", gap: 2 }}>
          <Box sx={{ display: { xs: "flex", md: "none" }, alignItems: "center", gap: 1 }}>
            <StorefrontIcon color="primary" />
            <Typography variant="h6" sx={{ fontWeight: 900 }}>
              Hypermarket
            </Typography>
          </Box>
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
          {mode === "register" ? (
            <Box sx={{ display: "flex", gap: 1 }}>
              <Button
                fullWidth
                size="small"
                variant={role === "buyer" ? "contained" : "outlined"}
                color="inherit"
                onClick={() => setRole("buyer")}
              >
                Я покупатель
              </Button>
              <Button
                fullWidth
                size="small"
                variant={role === "seller" ? "contained" : "outlined"}
                color="inherit"
                onClick={() => setRole("seller")}
              >
                Я продавец
              </Button>
            </Box>
          ) : null}
          <Button fullWidth size="small" color="inherit" onClick={() => setMode(mode === "login" ? "register" : "login")}>
            {mode === "login" ? "Создать новый аккаунт" : "У меня уже есть аккаунт"}
          </Button>
          {error ? <Alert severity={error.startsWith("Аккаунт создан") ? "success" : "warning"}>{error}</Alert> : null}
          <Alert severity="info">
            Демо-доступ: <Box component="strong">demo / password123</Box> — покупатель,{" "}
            <Box component="strong">admin / password123</Box> — админка.
          </Alert>
        </CardContent>
      </Card>
    </Box>
  );
}
