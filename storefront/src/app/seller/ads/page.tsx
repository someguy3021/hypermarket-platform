"use client";

// Seller ads (S7): self-serve carousel banners with impression/click
// stats, plus the per-card boost state summary.
import AddIcon from "@mui/icons-material/Add";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Chip from "@mui/material/Chip";
import Paper from "@mui/material/Paper";
import TextField from "@mui/material/TextField";
import Typography from "@mui/material/Typography";
import { useCallback, useEffect, useState } from "react";

import { SellerCabinetLayout } from "@/widgets/seller-cabinet";

type Banner = {
  id: string;
  title: string;
  subtitle: string;
  cta_href: string;
  color_from: string;
  color_to: string;
  active: boolean;
  impressions: number;
  clicks: number;
};

function authHeaders(contentType?: string): Record<string, string> {
  const headers: Record<string, string> = {};
  if (contentType) {
    headers["Content-Type"] = contentType;
  }
  const token = localStorage.getItem("hm_access");
  if (token) {
    headers["Authorization"] = `Bearer ${token}`;
  }
  return headers;
}

/* oxlint-disable react/set-state-in-effect -- fetch-on-mount client
   pages: the setState inside these mount effects is the sanctioned
   client-only data loading pattern for this demo storefront. */
export default function SellerAdsPage() {
  const [banners, setBanners] = useState<Banner[] | null>(null);
  const [error, setError] = useState("");
  const [form, setForm] = useState({ title: "", subtitle: "", cta: "/" });

  const load = useCallback(async () => {
    try {
      const res = await fetch("/api/v1/seller/banners", { headers: authHeaders() });
      if (!res.ok) {
        throw new Error(`gateway ${res.status}`);
      }
      const data = (await res.json()) as { banners?: Banner[] };
      setBanners(data.banners ?? []);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Баннеры недоступны");
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  async function create() {
    if (!form.title.trim()) {
      setError("Укажите заголовок баннера");
      return;
    }
    const res = await fetch("/api/v1/seller/banners", {
      method: "POST",
      headers: authHeaders("application/json"),
      body: JSON.stringify({
        title: form.title,
        subtitle: form.subtitle,
        cta_href: form.cta || "/",
      }),
    });
    if (!res.ok) {
      setError(`Не удалось создать баннер (${res.status})`);
      return;
    }
    setError("");
    setForm({ title: "", subtitle: "", cta: "/" });
    await load();
  }

  return (
    <SellerCabinetLayout>
      <Typography variant="h5" component="h1" sx={{ fontWeight: 700, mb: 2.5 }}>
        Реклама
      </Typography>
      {error ? (
        <Paper variant="outlined" sx={{ p: 2, borderRadius: 3, mb: 2, borderColor: "error.main" }}>
          <Typography variant="body2" color="error">{error}</Typography>
        </Paper>
      ) : null}

      <Paper variant="outlined" sx={{ borderRadius: 3, p: 2.5, mb: 2.5 }}>
        <Typography variant="subtitle2" sx={{ mb: 1.5, fontWeight: 700 }}>
          Новый баннер в карусели главной
        </Typography>
        <Box sx={{ display: "flex", flexWrap: "wrap", gap: 1.5 }}>
          <TextField
            size="small"
            label="Заголовок"
            value={form.title}
            onChange={(e) => setForm({ ...form, title: e.target.value })}
            sx={{ minWidth: 220, flexGrow: 1 }}
          />
          <TextField
            size="small"
            label="Ссылка перехода"
            value={form.cta}
            onChange={(e) => setForm({ ...form, cta: e.target.value })}
            sx={{ width: 200 }}
          />
          <Button variant="contained" startIcon={<AddIcon />} onClick={create}>
            Запустить
          </Button>
        </Box>
        <TextField
          size="small"
          label="Подзаголовок (необязательно)"
          fullWidth
          value={form.subtitle}
          onChange={(e) => setForm({ ...form, subtitle: e.target.value })}
          sx={{ mt: 1.5 }}
        />
        <Typography variant="caption" color="text.disabled" sx={{ display: "block", mt: 1 }}>
          Баннер появится в карусели на главной странице и соберёт показы и клики.
        </Typography>
      </Paper>

      <Box sx={{ display: "flex", flexDirection: "column", gap: 1.5 }}>
        {banners === null ? (
          <Typography variant="body2" color="text.secondary">Загрузка…</Typography>
        ) : banners.length === 0 ? (
          <Typography variant="body2" color="text.secondary">Баннеров пока нет</Typography>
        ) : (
          banners.map((b) => (
            <Paper key={b.id} variant="outlined" sx={{ borderRadius: 3, overflow: "hidden" }}>
              <Box
                sx={{
                  p: 2.5,
                  background: `linear-gradient(120deg, ${b.color_from}, ${b.color_to})`,
                  color: "#fff",
                }}
              >
                <Typography variant="subtitle1" sx={{ fontWeight: 700 }}>
                  {b.title}
                </Typography>
                {b.subtitle ? (
                  <Typography variant="body2" sx={{ opacity: 0.9 }}>{b.subtitle}</Typography>
                ) : null}
              </Box>
              <Box sx={{ display: "flex", gap: 1, alignItems: "center", p: 1.5, flexWrap: "wrap" }}>
                <Chip size="small" variant="outlined" label={`${b.impressions} показов`} />
                <Chip size="small" variant="outlined" label={`${b.clicks} кликов`} />
                <Chip
                  size="small"
                  color={b.active ? "success" : "default"}
                  label={b.active ? "Активен" : "Выключен"}
                />
                <Typography variant="caption" color="text.secondary" sx={{ ml: "auto" }}>
                  CTR {b.impressions > 0 ? `${Math.round((b.clicks / b.impressions) * 100)}%` : "—"}
                </Typography>
              </Box>
            </Paper>
          ))
        )}
      </Box>
    </SellerCabinetLayout>
  );
}
