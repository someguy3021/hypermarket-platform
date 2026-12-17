"use client";

import { createTheme } from "@mui/material/styles";

// Storefront theme: the marketplace's Ozon-inspired palette (primary blue,
// discount pink) expressed as an MUI theme. All UI kits hang off this single
// source of brand color — components never hardcode hex values.
export const theme = createTheme({
  palette: {
    primary: { main: "#005bff" },
    error: { main: "#f91155" },
    success: { main: "#0caf60" },
    background: { default: "#f8fafc", paper: "#ffffff" },
    text: { primary: "#0f172a", secondary: "#64748b" },
    divider: "#e2e8f0",
  },
  shape: { borderRadius: 10 },
  typography: {
    fontFamily:
      "ui-sans-serif, system-ui, -apple-system, 'Segoe UI', Roboto, Arial, sans-serif",
    button: { textTransform: "none", fontWeight: 600 },
  },
  components: {
    MuiButton: { defaultProps: { disableElevation: true } },
  },
});
