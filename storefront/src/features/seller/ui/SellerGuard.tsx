"use client";

// Seller cabinet guard: checks the stored JWT role, redirects buyers to
// /login. Everything under /seller renders through this wrapper.
import Button from "@mui/material/Button";
import Box from "@mui/material/Box";
import CircularProgress from "@mui/material/CircularProgress";
import Typography from "@mui/material/Typography";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import type { ReactNode } from "react";

export function SellerGuard({ children }: { children: ReactNode }) {
  const router = useRouter();
  // localStorage is the client-side session source. The lazy initializer
  // runs on the client's first render; SSR stays on "checking". A hydration
  // difference here is intentional — the guard decides post-mount.
  const [state, setState] = useState<"checking" | "ok" | "denied">(() => {
    if (typeof window === "undefined") {
      return "checking";
    }
    const role = localStorage.getItem("hm_role");
    if (!localStorage.getItem("hm_access")) {
      return "denied";
    }
    return role === "seller" || role === "admin" ? "ok" : "denied";
  });

  useEffect(() => {
    if (state === "checking") {
      // SSR pass completed — evaluate the mount-time localStorage read.
      // The sync setState here is the sanctioned client-only gate pattern
      // (one-shot, no cascading render): silenced for this line.
      //
      // oxlint-disable-next-line react/set-state-in-effect
      const role = localStorage.getItem("hm_role");
      setState(!localStorage.getItem("hm_access") ? "denied" : role === "seller" || role === "admin" ? "ok" : "denied");
    }
  }, [state]);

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
