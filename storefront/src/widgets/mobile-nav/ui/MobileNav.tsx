"use client";

// Bottom tab bar — the phone nav in the style of the Ozon app. Shown below
// the md breakpoint; the desktop header links take over above it.
import HomeIcon from "@mui/icons-material/Home";
import PersonIcon from "@mui/icons-material/Person";
import ReceiptLongIcon from "@mui/icons-material/ReceiptLong";
import SearchIcon from "@mui/icons-material/Search";
import ShoppingBagIcon from "@mui/icons-material/ShoppingBag";
import BottomNavigation from "@mui/material/BottomNavigation";
import BottomNavigationAction from "@mui/material/BottomNavigationAction";
import Paper from "@mui/material/Paper";
import NextLink from "next/link";
import { usePathname } from "next/navigation";

const TABS = [
  { href: "/", label: "Главная", icon: HomeIcon },
  { href: "/search", label: "Поиск", icon: SearchIcon },
  { href: "/cart", label: "Корзина", icon: ShoppingBagIcon },
  { href: "/orders", label: "Заказы", icon: ReceiptLongIcon },
  { href: "/login", label: "Профиль", icon: PersonIcon },
];

export function MobileNav() {
  const pathname = usePathname();
  const value = TABS.find((t) => t.href === pathname)?.href ?? "/";

  return (
    <Paper
      component="nav"
      elevation={3}
      square
      sx={{
        position: "fixed",
        bottom: 0,
        left: 0,
        right: 0,
        zIndex: 40,
        borderTop: 1,
        borderColor: "divider",
        display: { xs: "block", md: "none" },
      }}
    >
      <BottomNavigation showLabels value={value}>
        {TABS.map((t) => (
          <BottomNavigationAction
            key={t.href}
            component={NextLink}
            href={t.href}
            label={t.label}
            value={t.href}
            icon={<t.icon />}
          />
        ))}
      </BottomNavigation>
    </Paper>
  );
}
