"use client";

// "Recently viewed" rail on the home page: client-side history from
// localStorage, rendered only after mount (SSR markup stays stable).
import Box from "@mui/material/Box";
import Link from "@mui/material/Link";
import Paper from "@mui/material/Paper";
import Typography from "@mui/material/Typography";
import NextLink from "next/link";
import { useEffect, useState } from "react";

import type { Product } from "@/entities/product";
import { formatPrice } from "@/shared/lib/money";
import { getRecent } from "@/shared/lib/collections";

export function RecentlyViewed() {
  const [items, setItems] = useState<Product[]>([]);

  useEffect(() => {
    setItems(getRecent());
    const sync = () => setItems(getRecent());
    window.addEventListener("hm-collections", sync);
    return () => window.removeEventListener("hm-collections", sync);
  }, []);

  if (items.length === 0) {
    return null;
  }

  return (
    <Box sx={{ mt: 4 }}>
      <Typography variant="h6" sx={{ fontWeight: 700, mb: 1.5 }}>
        Вы недавно смотрели
      </Typography>
      <Box sx={{ display: "flex", gap: 1.5, overflowX: "auto", pb: 1 }}>
        {items.slice(0, 8).map((p) => (
          <Paper
            key={p.id}
            variant="outlined"
            sx={{ minWidth: 148, width: 148, borderRadius: 3, overflow: "hidden" }}
          >
            <Link component={NextLink} href={`/product/${p.id}`} underline="none" color="text.primary">
              <Box
                component="img"
                src={p.image_url}
                alt={p.title}
                sx={{ width: "100%", aspectRatio: "1 / 1", objectFit: "cover", display: "block" }}
              />
              <Box sx={{ p: 1 }}>
                <Typography
                  variant="caption"
                  sx={{
                    display: "-webkit-box",
                    WebkitLineClamp: 2,
                    WebkitBoxOrient: "vertical",
                    overflow: "hidden",
                    minHeight: 30,
                    lineHeight: 1.3,
                  }}
                >
                  {p.title}
                </Typography>
                <Typography variant="body2" sx={{ fontWeight: 700, mt: 0.5 }}>
                  {formatPrice(p.price)}
                </Typography>
              </Box>
            </Link>
          </Paper>
        ))}
      </Box>
    </Box>
  );
}
