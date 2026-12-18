"use client";

// Seller cabinet shell: role guard + sidebar navigation. FSD: this is the
// widget that composes the cabinet; pages render their content inside.
import AccountBalanceIcon from "@mui/icons-material/AccountBalance";
import CampaignIcon from "@mui/icons-material/Campaign";
import LiveHelpIcon from "@mui/icons-material/LiveHelp";
import ForumIcon from "@mui/icons-material/Forum";
import Inventory2Icon from "@mui/icons-material/Inventory2";
import InsightsIcon from "@mui/icons-material/Insights";
import LogoutIcon from "@mui/icons-material/Logout";
import ReceiptLongIcon from "@mui/icons-material/ReceiptLong";
import Box from "@mui/material/Box";
import Paper from "@mui/material/Paper";
import Button from "@mui/material/Button";
import Divider from "@mui/material/Divider";
import List from "@mui/material/List";
import ListItemButton from "@mui/material/ListItemButton";
import ListItemIcon from "@mui/material/ListItemIcon";
import ListItemText from "@mui/material/ListItemText";
import Typography from "@mui/material/Typography";
import NextLink from "next/link";
import { usePathname } from "next/navigation";
import type { ReactNode } from "react";

import { SellerGuard } from "@/features/seller/ui/SellerGuard";

const NAV = [
  { href: "/seller", label: "Дашборд", icon: InsightsIcon },
  { href: "/seller/orders", label: "Заказы", icon: ReceiptLongIcon },
  { href: "/seller/products", label: "Товары", icon: Inventory2Icon },
  { href: "/seller/finance", label: "Финансы", icon: AccountBalanceIcon },
  { href: "/seller/ads", label: "Реклама", icon: CampaignIcon },
  { href: "/seller/reviews", label: "Отзывы", icon: ForumIcon },
  { href: "/seller/questions", label: "Q&A", icon: LiveHelpIcon },
];

export function SellerCabinetLayout({ children }: { children: ReactNode }) {
  const pathname = usePathname();

  return (
    <SellerGuard>
      <Box sx={{ display: "grid", gridTemplateColumns: { xs: "1fr", md: "220px 1fr" }, gap: 3, alignItems: "start" }}>
        <Paper variant="outlined" sx={{ borderRadius: 3, p: 1 }}>
          <Typography variant="overline" sx={{ px: 2, fontWeight: 700, color: "primary.main" }}>
            Кабинет продавца
          </Typography>
          <List dense disablePadding>
            {NAV.map((n) => {
              const active = pathname === n.href;
              return (
                <ListItemButton
                  key={n.href}
                  component={NextLink}
                  href={n.href}
                  selected={active}
                  sx={{ borderRadius: 2, mb: 0.5 }}
                >
                  <ListItemIcon sx={{ minWidth: 36 }}>
                    <n.icon fontSize="small" />
                  </ListItemIcon>
                  <ListItemText primary={n.label} slotProps={{ primary: { variant: "body2" } }} />
                </ListItemButton>
              );
            })}
          </List>
          <Divider sx={{ my: 1 }} />
          <Box sx={{ px: 1, pb: 1 }}>
            <Button
              fullWidth
              size="small"
              color="inherit"
              startIcon={<LogoutIcon />}
              onClick={() => {
                ["hm_access", "hm_refresh", "hm_role"].forEach((k) => localStorage.removeItem(k));
                window.location.href = "/";
              }}
            >
              Выйти
            </Button>
          </Box>
        </Paper>
        <Box component="section" sx={{ minWidth: 0 }}>
          {children}
        </Box>
      </Box>
    </SellerGuard>
  );
}
