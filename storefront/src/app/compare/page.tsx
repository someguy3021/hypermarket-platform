"use client";

import BalanceIcon from "@mui/icons-material/Balance";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Chip from "@mui/material/Chip";
import Paper from "@mui/material/Paper";
import Table from "@mui/material/Table";
import TableBody from "@mui/material/TableBody";
import TableCell from "@mui/material/TableCell";
import TableContainer from "@mui/material/TableContainer";
import TableRow from "@mui/material/TableRow";
import Typography from "@mui/material/Typography";
import Image from "next/image";
import NextLink from "next/link";
import { useMemo } from "react";

import { formatPrice } from "@/shared/lib/money";
import { useCollection, COLLECTION_KEYS } from "@/shared/lib/collections";
import { EmptyState } from "@/shared/ui/empty-state";

export default function ComparePage() {
  const items = useCollection(COLLECTION_KEYS.compare);

  // Union of attribute keys across the compared products — the comparison
  // rows. Missing values render as a dash.
  const attrKeys = useMemo(() => {
    const set = new Set<string>();
    for (const p of items) {
      for (const a of p.attributes ?? []) {
        set.add(a.title);
      }
    }
    return [...set];
  }, [items]);

  if (items.length === 0) {
    return (
      <EmptyState
        icon={<BalanceIcon sx={{ fontSize: 56 }} />}
        title="Сравнивать нечего"
        text="Добавьте до четырёх товаров кнопкой весов на карточке — здесь появится таблица характеристик."
        action={{ label: "В каталог", href: "/" }}
      />
    );
  }

  return (
    <Box>
      <Typography variant="h5" sx={{ fontWeight: 700, mb: 2 }}>
        Сравнение
      </Typography>
      <TableContainer component={Paper} variant="outlined" sx={{ borderRadius: 3 }}>
        <Table size="small">
          <TableBody>
            <TableRow>
              <TableCell sx={{ width: 160, color: "text.secondary" }}>Товар</TableCell>
              {items.map((p) => (
                <TableCell key={p.id}>
                  <Box
                    component={NextLink}
                    href={`/product/${p.id}`}
                    sx={{ display: "block", textDecoration: "none", color: "text.primary" }}
                  >
                    <Box
                      sx={{
                        position: "relative",
                        width: 96,
                        height: 96,
                        borderRadius: 3,
                        overflow: "hidden",
                      }}
                    >
                      <Image
                        src={p.image_url}
                        alt={p.title}
                        fill
                        sizes="96px"
                        style={{ objectFit: "cover" }}
                      />
                    </Box>
                    <Typography variant="body2" sx={{ mt: 1, fontWeight: 500 }}>
                      {p.title}
                    </Typography>
                  </Box>
                </TableCell>
              ))}
            </TableRow>
            <TableRow>
              <TableCell sx={{ color: "text.secondary" }}>Цена</TableCell>
              {items.map((p) => (
                <TableCell key={p.id}>
                  <Typography variant="body1" sx={{ fontWeight: 700, color: p.discount_percent ? "error.main" : "text.primary" }}>
                    {formatPrice(p.price)}
                  </Typography>
                </TableCell>
              ))}
            </TableRow>
            <TableRow>
              <TableCell sx={{ color: "text.secondary" }}>Бренд</TableCell>
              {items.map((p) => (
                <TableCell key={p.id}>{p.brand}</TableCell>
              ))}
            </TableRow>
            <TableRow>
              <TableCell sx={{ color: "text.secondary" }}>Категория</TableCell>
              {items.map((p) => (
                <TableCell key={p.id}>
                  <Chip size="small" label={p.category} variant="outlined" />
                </TableCell>
              ))}
            </TableRow>
            {attrKeys.map((key) => (
              <TableRow key={key}>
                <TableCell sx={{ color: "text.secondary" }}>{key}</TableCell>
                {items.map((p) => (
                  <TableCell key={p.id}>
                    {p.attributes?.find((a) => a.title === key)?.display ?? "—"}
                  </TableCell>
                ))}
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </TableContainer>
      <Button component={NextLink} href="/" variant="text" sx={{ mt: 2 }}>
        ← Продолжить покупки
      </Button>
    </Box>
  );
}
