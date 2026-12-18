"use client";

// Seller finance (S6): the platform-commission report — totals cards,
// settled lines and the CSV spreadsheet export.
import DownloadIcon from "@mui/icons-material/Download";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Chip from "@mui/material/Chip";
import Paper from "@mui/material/Paper";
import Table from "@mui/material/Table";
import TableBody from "@mui/material/TableBody";
import TableCell from "@mui/material/TableCell";
import TableContainer from "@mui/material/TableContainer";
import TableHead from "@mui/material/TableHead";
import TableRow from "@mui/material/TableRow";
import Typography from "@mui/material/Typography";
import { useCallback, useEffect, useState } from "react";

import { formatPrice } from "@/shared/lib/money";
import { SellerCabinetLayout } from "@/widgets/seller-cabinet";

type FinanceLine = {
  order_id: string;
  created_at: string;
  sku: string;
  title: string;
  quantity: number;
  revenue_minor: number;
  commission_percent: number;
  platform_fee_minor: number;
  payout_minor: number;
  order_status: string;
};

type FinanceTotals = {
  revenue_minor: number;
  fees_minor: number;
  payout_minor: number;
  paid_lines: number;
  currency: string;
};

type FinanceReport = {
  lines: FinanceLine[];
  totals: FinanceTotals;
  next_cursor?: string;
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

function rub(minor: number, currency = "RUB"): string {
  return formatPrice({ minor_units: minor, currency });
}

/* oxlint-disable react/set-state-in-effect -- fetch-on-mount client
   pages: the setState inside these mount effects is the sanctioned
   client-only data loading pattern for this demo storefront. */
export default function SellerFinancePage() {
  const [report, setReport] = useState<FinanceReport | null>(null);
  const [error, setError] = useState("");

  // The CSV needs the Authorization header, so a plain <a href> would 401:
  // fetch it as a blob and hand it to the browser as a download instead.
  const downloadCsv = useCallback(async () => {
    try {
      const res = await fetch("/api/v1/seller/finance.csv", {
        headers: authHeaders(),
      });
      if (!res.ok) {
        throw new Error(`gateway ${res.status}`);
      }
      const url = URL.createObjectURL(await res.blob());
      const a = document.createElement("a");
      a.href = url;
      a.download = "finance-report.csv";
      a.click();
      URL.revokeObjectURL(url);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Не удалось скачать CSV");
    }
  }, []);

  const load = useCallback(async () => {
    try {
      const res = await fetch("/api/v1/seller/finance?limit=50", {
        headers: authHeaders(),
      });
      if (!res.ok) {
        throw new Error(`gateway ${res.status}`);
      }
      setReport((await res.json()) as FinanceReport);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Финансовый отчёт недоступен");
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const totals = report?.totals;
  const cards: { label: string; value: string; hint?: string }[] = totals
    ? [
        {
          label: "Оборот (оплачено)",
          value: rub(totals.revenue_minor, totals.currency),
          hint: `${totals.paid_lines} позиций`,
        },
        {
          label: "Комиссия платформы",
          value: rub(totals.fees_minor, totals.currency),
          hint: "снапшот тарифа на момент заказа",
        },
        {
          label: "К выплате",
          value: rub(totals.payout_minor, totals.currency),
          hint: "оборот минус комиссия",
        },
      ]
    : [];

  return (
    <SellerCabinetLayout>
      <Box
        sx={{
          display: "flex",
          justifyContent: "space-between",
          alignItems: "center",
          mb: 2.5,
          flexWrap: "wrap",
          gap: 1,
        }}
      >
        <Typography variant="h5" component="h1" sx={{ fontWeight: 700 }}>
          Финансы
        </Typography>
        <Button
          variant="outlined"
          size="small"
          startIcon={<DownloadIcon />}
          onClick={() => void downloadCsv()}
        >
          Экспорт CSV
        </Button>
      </Box>

      {error ? (
        <Paper variant="outlined" sx={{ p: 2, borderRadius: 3, mb: 2, borderColor: "error.main" }}>
          <Typography variant="body2" color="error">{error}</Typography>
        </Paper>
      ) : null}

      <Box sx={{ display: "flex", gap: 2, flexWrap: "wrap", mb: 2.5 }}>
        {cards.map((c) => (
          <Paper key={c.label} variant="outlined" sx={{ borderRadius: 3, p: 2, minWidth: 200, flexGrow: 1 }}>
            <Typography
              variant="caption"
              sx={{ fontWeight: 700, textTransform: "uppercase", letterSpacing: 1, color: "text.secondary" }}
            >
              {c.label}
            </Typography>
            <Typography variant="h6" sx={{ fontWeight: 700, mt: 0.5 }}>{c.value}</Typography>
            {c.hint ? (
              <Typography variant="caption" color="text.disabled">{c.hint}</Typography>
            ) : null}
          </Paper>
        ))}
        {!totals && !error ? (
          <Typography variant="body2" color="text.secondary">Загрузка…</Typography>
        ) : null}
      </Box>

      <TableContainer component={Paper} variant="outlined" sx={{ borderRadius: 3 }}>
        <Table size="small">
          <TableHead>
            <TableRow>
              <TableCell>Заказ</TableCell>
              <TableCell>Дата</TableCell>
              <TableCell>Товар</TableCell>
              <TableCell align="right">Кол-во</TableCell>
              <TableCell align="right">Оборот</TableCell>
              <TableCell align="right">Комиссия</TableCell>
              <TableCell align="right">К выплате</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {(report?.lines ?? []).map((l) => (
              <TableRow key={`${l.order_id}-${l.sku}`}>
                <TableCell>
                  <Chip size="small" variant="outlined" label={`…${l.order_id.slice(0, 8)}`} />
                </TableCell>
                <TableCell sx={{ whiteSpace: "nowrap" }}>
                  {new Date(l.created_at).toLocaleDateString("ru-RU")}
                </TableCell>
                <TableCell>{l.title}</TableCell>
                <TableCell align="right">{l.quantity}</TableCell>
                <TableCell align="right">{rub(l.revenue_minor)}</TableCell>
                <TableCell align="right" sx={{ color: "text.secondary" }}>
                  {rub(l.platform_fee_minor)}{" "}
                  <Typography component="span" variant="caption" color="text.disabled">
                    ({l.commission_percent}%)
                  </Typography>
                </TableCell>
                <TableCell align="right" sx={{ fontWeight: 600 }}>
                  {rub(l.payout_minor)}
                </TableCell>
              </TableRow>
            ))}
            {report !== null && report.lines.length === 0 ? (
              <TableRow>
                <TableCell colSpan={7}>
                  <Typography variant="body2" color="text.secondary" sx={{ py: 1 }}>
                    Оплаченных заказов пока нет
                  </Typography>
                </TableCell>
              </TableRow>
            ) : null}
          </TableBody>
        </Table>
      </TableContainer>
    </SellerCabinetLayout>
  );
}
