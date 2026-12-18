"use client";

// Seller cabinet guard: the role gate is a client-side localStorage read
// exposed through useSyncExternalStore (SSR snapshot = checking).
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import CircularProgress from "@mui/material/CircularProgress";
import Typography from "@mui/material/Typography";
import { useSyncExternalStore } from "react";
import { useRouter } from "next/navigation";
import type { ReactNode } from "react";

const emptySubscribe = () => () => {};

function readRole(): "checking" | "ok" | "denied" {
  if (typeof window === "undefined") {
    return "checking";
  }
  const role = window.localStorage.getItem("hm_role");
  if (!window.localStorage.getItem("hm_access")) {
    return "denied";
  }
  return role === "seller" || role === "admin" ? "ok" : "denied";
}

export function useSellerRole(): "checking" | "ok" | "denied" {
  return useSyncExternalStore(emptySubscribe, readRole, () => "checking");
}

export function SellerGuard({ children }: { children: ReactNode }) {
  const router = useRouter();
  const state = useSellerRole();

  if (state === "checking") {
    return (
      <Box sx={{ display: "flex", justifyContent: "center", py: 8 }}>
        <CircularProgress />
      </Box>
    );
  }
  if (state === "denied") {
    return (
      <Box sx={{ textAlign: "center", py: 10 }}>
        <Typography variant="h5" sx={{ fontWeight: 700, mb: 1 }}>
          Кабинет продавца
        </Typography>
        <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>
          Нужен вход с ролью продавца. Демо: seller / password123
        </Typography>
        <Button variant="contained" onClick={() => router.push("/login")}>
          Войти
        </Button>
      </Box>
    );
  }
  return <>{children}</>;
}
