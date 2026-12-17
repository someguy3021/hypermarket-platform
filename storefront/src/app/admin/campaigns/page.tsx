"use client";

import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Chip from "@mui/material/Chip";
import List from "@mui/material/List";
import ListItem from "@mui/material/ListItem";
import ListItemText from "@mui/material/ListItemText";
import Paper from "@mui/material/Paper";
import TextField from "@mui/material/TextField";
import Typography from "@mui/material/Typography";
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
    <Box sx={{ display: "flex", flexDirection: "column", gap: 3 }}>
      <Typography variant="h5" component="h1" sx={{ fontWeight: 700 }}>
        Кампании
      </Typography>
      {error ? <Alert severity="warning">{error}</Alert> : null}

      <Paper variant="outlined" sx={{ borderRadius: 3, p: 2, display: "flex", flexWrap: "wrap", gap: 1.5, alignItems: "center" }}>
        <TextField size="small" placeholder="Название" label="Название" value={name} onChange={(e) => setName(e.target.value)} />
        <TextField size="small" placeholder="%" label="Скидка" value={discount} onChange={(e) => setDiscount(e.target.value)} sx={{ width: 110 }} />
        <TextField
          size="small"
          placeholder="SKU через запятую, напр. HM-AU-005,HM-SP-004"
          label="SKU"
          value={skus}
          onChange={(e) => setSkus(e.target.value)}
          sx={{ minWidth: 260, flexGrow: 1 }}
        />
        <Button onClick={create} variant="contained">Создать (неактивной)</Button>
      </Paper>

      <Paper variant="outlined" sx={{ borderRadius: 3 }}>
        <List sx={{ py: 0 }}>
          {(campaigns ?? []).map((c) => (
            <ListItem
              key={c.id}
              divider
              secondaryAction={
                <Box sx={{ display: "flex", alignItems: "center", gap: 1 }}>
                  <Chip size="small" color={c.active ? "success" : "default"} label={c.active ? "активна" : "выключена"} />
                  <Button size="small" onClick={() => toggle(c)}>
                    {c.active ? "выключить" : "включить"}
                  </Button>
                  <Button size="small" color="error" onClick={() => remove(c)}>
                    удалить
                  </Button>
                </Box>
              }
            >
              <ListItemText
                primary={c.name}
                secondary={`−${c.discount_percent}% на ${c.skus.join(", ")}`}
                slotProps={{ primary: { sx: { fontWeight: 600 } } }}
              />
            </ListItem>
          ))}
          {campaigns !== null && campaigns.length === 0 ? (
            <ListItem>
              <ListItemText primary="Кампаний пока нет" slotProps={{ primary: { color: "text.secondary" } }} />
            </ListItem>
          ) : null}
        </List>
      </Paper>
    </Box>
  );
}
