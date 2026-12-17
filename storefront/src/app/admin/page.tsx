"use client";

import Alert from "@mui/material/Alert";
import Box from "@mui/material/Box";
import Chip from "@mui/material/Chip";
import List from "@mui/material/List";
import ListItem from "@mui/material/ListItem";
import ListItemText from "@mui/material/ListItemText";
import Paper from "@mui/material/Paper";
import Typography from "@mui/material/Typography";
import { useEffect, useState } from "react";

const GATEWAY = process.env.NEXT_PUBLIC_GATEWAY_URL ?? "http://localhost:8090";

type Order = { id: string; status: string; total: { minor_units: number; currency: string }; user_id?: string };
type Notification = { id: string; text: string; created_at: string };

function Section({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <Box>
      <Typography
        variant="caption"
        sx={{ fontWeight: 700, textTransform: "uppercase", letterSpacing: 1, color: "text.secondary" }}
      >
        {title}
      </Typography>
      <Paper variant="outlined" sx={{ borderRadius: 3, mt: 1 }}>
        <List sx={{ py: 0 }}>{children}</List>
      </Paper>
    </Box>
  );
}

export default function AdminPage() {
  const [orders, setOrders] = useState<Order[] | null>(null);
  const [notifications, setNotifications] = useState<Notification[]>([]);
  const [error, setError] = useState("");

  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const token = localStorage.getItem("hm_access");
        const headers = { Authorization: `Bearer ${token ?? ""}` };
        const [ordersRes, notifRes] = await Promise.all([
          fetch(`${GATEWAY}/api/v1/admin/orders?limit=20`, { headers }),
          fetch(`${GATEWAY}/api/v1/admin/notifications?limit=20`, { headers }),
        ]);
        if (ordersRes.status === 403 || ordersRes.status === 401) {
          if (!cancelled) setError("Нужен вход под администратором (/login).");
          return;
        }
        const fetchedOrders = (await ordersRes.json()).orders ?? [];
        const notifs = (await notifRes.json()).notifications ?? [];
        if (!cancelled) {
          setOrders(fetchedOrders);
          setNotifications(notifs);
        }
      } catch {
        if (!cancelled) setError("Админ-API недоступно");
      }
    })();
    return () => {
      cancelled = true;
    };
  }, []);

  return (
    <Box sx={{ display: "flex", flexDirection: "column", gap: 3 }}>
      <Typography variant="h5" component="h1" sx={{ fontWeight: 700 }}>
        Админка
      </Typography>
      {error ? <Alert severity="warning">{error}</Alert> : null}
      <Section title="Заказы">
        {(orders ?? []).map((o) => (
          <ListItem key={o.id} divider
            secondaryAction={<Chip size="small" label={o.status} />}
          >
            <ListItemText
              primary={o.id.slice(0, 8)}
              slotProps={{ primary: { sx: { fontFamily: "monospace", fontSize: 13 } } }}
            />
          </ListItem>
        ))}
        {orders !== null && orders.length === 0 ? (
          <ListItem><ListItemText primary="Пока нет заказов" slotProps={{ primary: { color: "text.secondary" } }} /></ListItem>
        ) : null}
      </Section>
      <Section title="Нотификации (из Kafka)">
        {notifications.map((n) => (
          <ListItem key={n.id} divider>
            <ListItemText primary={n.text} slotProps={{ primary: { variant: "body2" } }} />
          </ListItem>
        ))}
        {notifications.length === 0 ? (
          <ListItem><ListItemText primary="Пока пусто" slotProps={{ primary: { color: "text.secondary" } }} /></ListItem>
        ) : null}
      </Section>
    </Box>
  );
}
