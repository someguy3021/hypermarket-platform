"use client";

// Favorite / compare toggles overlaid on the card artwork. Client-side
// collections (localStorage) — identity-bound lists arrive with profile.
import BalanceIcon from "@mui/icons-material/Balance";
import FavoriteIcon from "@mui/icons-material/Favorite";
import FavoriteBorderIcon from "@mui/icons-material/FavoriteBorder";
import IconButton from "@mui/material/IconButton";
import Stack from "@mui/material/Stack";

import type { Product } from "@/entities/product";
import { useCollection, COLLECTION_KEYS, toggleCompare, toggleFavorite } from "@/shared/lib/collections";
import { useToast } from "@/shared/ui/toast";

export function CardActions({ product }: { product: Product }) {
  const toast = useToast();
  const fav = useCollection(COLLECTION_KEYS.favorites).some((x) => x.id === product.id);

  return (
    <Stack
      direction="column"
      spacing={0.5}
      sx={{ position: "absolute", top: 6, left: 6, zIndex: 2 }}
    >
      <IconButton
        size="small"
        aria-label={fav ? "Убрать из избранного" : "В избранное"}
        onClick={(e) => {
          e.preventDefault();
          e.stopPropagation();
          const now = toggleFavorite(product);
          toast(now ? "Добавлено в избранное" : "Убрано из избранного", "info");
        }}
        sx={{
          bgcolor: "rgba(255,255,255,0.9)",
          color: "#334155",
          "&:hover": { bgcolor: "rgba(255,255,255,1)", color: "#334155" },
        }}
      >
        {fav ? <FavoriteIcon color="error" fontSize="small" /> : <FavoriteBorderIcon fontSize="small" />}
      </IconButton>
      <IconButton
        size="small"
        aria-label="В сравнение"
        onClick={(e) => {
          e.preventDefault();
          e.stopPropagation();
          const res = toggleCompare(product);
          if (res === "full") {
            toast("В сравнении уже максимум товаров", "warning");
          } else {
            toast(res === "added" ? "Добавлено к сравнению" : "Убрано из сравнения", "info");
          }
        }}
        sx={{
          bgcolor: "rgba(255,255,255,0.9)",
          color: "#334155",
          "&:hover": { bgcolor: "rgba(255,255,255,1)", color: "#334155" },
        }}
      >
        <BalanceIcon fontSize="small" />
      </IconButton>
    </Stack>
  );
}
