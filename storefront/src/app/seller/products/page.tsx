"use client";

// Seller products: the merchant's own catalog (list comes from the live
// catalog via the by-skus lookup for the order lines; this page lists the
// merchant's products by fetching them through the catalog search).
import Paper from "@mui/material/Paper";
import Typography from "@mui/material/Typography";
import { SellerCabinetLayout } from "@/widgets/seller-cabinet";

// Phase S3 (creation/editing) lands with the catalog write API; the page
// keeps the cabinet navigation complete meanwhile.
export default function SellerProductsPage() {
  return (
    <SellerCabinetLayout>
      <Typography variant="h5" component="h1" sx={{ fontWeight: 700, mb: 2.5 }}>
        Товары
      </Typography>
      <Paper variant="outlined" sx={{ borderRadius: 3, p: 3 }}>
        <Typography variant="body2" color="text.secondary">
          Управление карточками и остатками появится вместе с write-API каталога
          (следующая фаза S3). Сейчас товары заведены централизованно —
          75 позиций официального магазина.
        </Typography>
      </Paper>
    </SellerCabinetLayout>
  );
}
