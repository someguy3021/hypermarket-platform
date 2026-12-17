"use client";

import BalanceIcon from "@mui/icons-material/Balance";
import FavoriteIcon from "@mui/icons-material/Favorite";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Typography from "@mui/material/Typography";
import NextLink from "next/link";
import { useEffect, useState } from "react";

import type { Product } from "@/entities/product";
import { getFavorites } from "@/shared/lib/collections";
import { EmptyState } from "@/shared/ui/empty-state";
import { ProductCard } from "@/widgets/product-card";

export default function FavoritesPage() {
  const [items, setItems] = useState<Product[] | null>(null);

  useEffect(() => {
    setItems(getFavorites());
    const sync = () => setItems(getFavorites());
    window.addEventListener("hm-collections", sync);
    return () => window.removeEventListener("hm-collections", sync);
  }, []);

  return (
    <Box>
      <Box sx={{ display: "flex", alignItems: "center", justifyContent: "space-between", mb: 2 }}>
        <Typography variant="h5" sx={{ fontWeight: 700 }}>
          Избранное
        </Typography>
        <Button component={NextLink} href="/compare" variant="outlined" size="small" startIcon={<BalanceIcon />}>
          Сравнение
        </Button>
      </Box>
      {items === null ? null : items.length === 0 ? (
        <EmptyState
          icon={<FavoriteIcon sx={{ fontSize: 56 }} />}
          title="В избранном пусто"
          text="Нажимайте на сердечко на карточках товаров — они появятся здесь."
          action={{ label: "В каталог", href: "/" }}
        />
      ) : (
        <Box
          sx={{
            display: "grid",
            gridTemplateColumns: { xs: "1fr 1fr", sm: "repeat(3, 1fr)", lg: "repeat(4, 1fr)" },
            gap: 2,
          }}
        >
          {items.map((p) => (
            <ProductCard key={p.id} product={p} />
          ))}
        </Box>
      )}
    </Box>
  );
}
