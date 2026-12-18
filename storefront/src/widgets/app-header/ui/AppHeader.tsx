"use client";

// Sticky application bar: brand, search, theme toggle and account links.
// On phones it collapses to a burger drawer + a full-width search row
// (the bottom tab bar takes over the main navigation).
import FavoriteIcon from "@mui/icons-material/Favorite";
import MenuIcon from "@mui/icons-material/Menu";
import PersonIcon from "@mui/icons-material/Person";
import ReceiptLongIcon from "@mui/icons-material/ReceiptLong";
import ShoppingBagIcon from "@mui/icons-material/ShoppingBag";
import StorefrontIcon from "@mui/icons-material/Storefront";
import AppBar from "@mui/material/AppBar";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Divider from "@mui/material/Divider";
import Drawer from "@mui/material/Drawer";
import IconButton from "@mui/material/IconButton";
import Link from "@mui/material/Link";
import List from "@mui/material/List";
import ListItemText from "@mui/material/ListItemText";
import ListItemButton from "@mui/material/ListItemButton";
import MenuList from "@mui/material/MenuList";
import Paper from "@mui/material/Paper";
import Popper from "@mui/material/Popper";
import Toolbar from "@mui/material/Toolbar";
import Typography from "@mui/material/Typography";
import NextLink from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useState } from "react";

import { SearchBox, type Category } from "@/features/search";
import { ThemeToggle } from "@/shared/ui/theme-toggle/ThemeToggle";

const NAV = [
  { href: "/orders", label: "Заказы", icon: ReceiptLongIcon },
  { href: "/cart", label: "Корзина", icon: ShoppingBagIcon },
];

const GATEWAY = process.env.NEXT_PUBLIC_GATEWAY_URL ?? "http://localhost:8090";

export function AppHeader() {
  const pathname = usePathname();
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [catOpen, setCatOpen] = useState(false);
  const [categories, setCategories] = useState<Category[]>([]);

  // The drawer is the catalog entry point on phones: fetch the category
  // tree once when it first opens.
  useEffect(() => {
    if (!drawerOpen || categories.length > 0) {
      return;
    }
    fetch(`${GATEWAY}/api/v1/categories`)
      .then((r) => (r.ok ? r.json() : Promise.reject(new Error(String(r.status)))))
      .then((d) => setCategories(d.categories ?? []))
      .catch(() => undefined);
  }, [drawerOpen, categories.length]);

  const drawer = (
    <Box sx={{ width: 280 }} role="presentation">
      <Box sx={{ px: 2, py: 2, display: "flex", alignItems: "center", gap: 1 }}>
        <StorefrontIcon color="primary" />
        <Typography variant="h6" sx={{ fontWeight: 900 }}>
          Hypermarket
        </Typography>
      </Box>
      <Divider />
      <MenuList>
        {[
          { href: "/", label: "Каталог", icon: StorefrontIcon },
          { href: "/search", label: "Поиск", icon: MenuIcon },
          ...NAV,
          { href: "/login", label: "Войти", icon: PersonIcon },
        ].map((item) => (
          <NextLink
            key={item.href}
            href={item.href}
            style={{ textDecoration: "none", color: "inherit" }}
            onClick={() => setDrawerOpen(false)}
          >
            <Box component="li" sx={{ px: 2, py: 1 }}>
              <Box sx={{ display: "flex", alignItems: "center", gap: 2 }}>
                <item.icon fontSize="small" sx={{ color: "primary.main" }} />
                <Typography variant="body1">{item.label}</Typography>
              </Box>
            </Box>
          </NextLink>
        ))}
      </MenuList>
      <Divider />
      <Box sx={{ px: 2, py: 1 }}>
        <Typography
          variant="caption"
          sx={{ fontWeight: 700, textTransform: "uppercase", letterSpacing: 1, color: "text.secondary" }}
        >
          Категории
        </Typography>
        <List dense disablePadding>
          {categories.map((cat) => (
            <ListItemButton
              key={cat.id}
              component={NextLink}
              href={`/search?category_id=${encodeURIComponent(cat.id)}`}
              dense
              sx={{ borderRadius: 2 }}
              onClick={() => setDrawerOpen(false)}
            >
              <ListItemText slotProps={{ primary: { variant: "body2" } }} primary={cat.title} />
            </ListItemButton>
          ))}
          {categories.length === 0 ? (
            <ListItemButton dense disabled>
              <ListItemText slotProps={{ primary: { variant: "body2" } }} primary="Загрузка…" />
            </ListItemButton>
          ) : null}
        </List>
      </Box>
    </Box>
  );

  return (
    <AppBar
      position="sticky"
      color="inherit"
      elevation={0}
      sx={{
        bgcolor: { xs: "background.paper", md: "primary.main" },
        color: { xs: "text.primary", md: "primary.contrastText" },
        borderBottom: { xs: 1, md: 0 },
        borderColor: "divider",
      }}
    >
      <Toolbar sx={{ gap: 1.5, flexWrap: "wrap" }}>
        <IconButton
          size="large"
          edge="start"
          color="inherit"
          aria-label="Открыть меню"
          sx={{ display: { md: "none" } }}
          onClick={() => setDrawerOpen(true)}
        >
          <MenuIcon />
        </IconButton>

        <Link
          component={NextLink}
          href="/"
          color="inherit"
          underline="none"
          sx={{ display: "flex", alignItems: "center", gap: 1 }}
        >
          <StorefrontIcon />
          <Typography variant="h6" sx={{ fontWeight: 900, letterSpacing: -0.5 }}>
            Hypermarket
          </Typography>
        </Link>

        {/* Desktop catalog popover: top-level categories over the search. */}
        <Box sx={{ display: { xs: "none", md: "block" } }} onMouseLeave={() => setCatOpen(false)}>
          <Button
            color="inherit"
            startIcon={<MenuIcon />}
            onClick={() => setCatOpen((o) => !o)}
            onMouseEnter={() => {
              setCatOpen(true);
              if (categories.length === 0) {
                fetch(`${GATEWAY}/api/v1/categories`)
                  .then((r) => (r.ok ? r.json() : Promise.reject(new Error(String(r.status)))))
                  .then((d) => setCategories(d.categories ?? []))
                  .catch(() => undefined);
              }
            }}
          >
            Каталог
          </Button>
          <Popper
            open={catOpen}
            placement="bottom-start"
            sx={{ zIndex: (t) => t.zIndex.appBar + 10 }}
          >
            <Paper
              elevation={8}
              sx={{ minWidth: 240, maxHeight: 480, overflowY: "auto", p: 1, bgcolor: "background.paper", border: 1, borderColor: "divider" }}
            >
              <List dense disablePadding>
                {categories.map((cat) => (
                  <ListItemButton
                    key={cat.id}
                    component={NextLink}
                    href={`/search?category_id=${encodeURIComponent(cat.id)}`}
                    dense
                    sx={{ borderRadius: 2 }}
                    onClick={() => setCatOpen(false)}
                  >
                    <ListItemText slotProps={{ primary: { variant: "body2" } }} primary={cat.title} />
                  </ListItemButton>
                ))}
                {categories.length === 0 ? (
                  <ListItemButton dense disabled>
                    <ListItemText slotProps={{ primary: { variant: "body2" } }} primary="Загрузка…" />
                  </ListItemButton>
                ) : null}
              </List>
            </Paper>
          </Popper>
        </Box>

        <Box sx={{ flexGrow: 1, order: { xs: 3, sm: 2 }, flexBasis: { xs: "100%", sm: "auto" } }}>
          <SearchBox />
        </Box>

        <Box sx={{ marginLeft: "auto", display: "flex", alignItems: "center", gap: 0.5 }}>
          {NAV.map((item) => {
            const active = pathname === item.href;
            return (
              <Button
                key={item.href}
                component={NextLink}
                href={item.href}
                color="inherit"
                startIcon={<item.icon />}
                sx={{
                  display: { xs: "none", md: "inline-flex" },
                  bgcolor: active ? "rgba(255,255,255,0.18)" : "transparent",
                }}
              >
                {item.label}
              </Button>
            );
          })}
          <IconButton
            component={NextLink}
            href="/favorites"
            color="inherit"
            aria-label="Избранное"
          >
            <FavoriteIcon />
          </IconButton>
          <IconButton
            component={NextLink}
            href="/login"
            color="inherit"
            aria-label="Профиль"
          >
            <PersonIcon />
          </IconButton>
          <ThemeToggle />
        </Box>
      </Toolbar>


      <Drawer open={drawerOpen} onClose={() => setDrawerOpen(false)}>
        {drawer}
      </Drawer>
    </AppBar>
  );
}
