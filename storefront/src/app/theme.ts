"use client";

import { createTheme } from "@mui/material/styles";

// Storefront theme: the marketplace's Ozon-inspired palette expressed as an
// MUI theme with light and dark color schemes (cssVariables mode). Every
// component pulls colors from the palette — no raw hex outside this file.
const sharedTypography = {
  fontFamily:
    "var(--font-inter), ui-sans-serif, system-ui, -apple-system, 'Segoe UI', Roboto, Arial, sans-serif",
  button: { textTransform: "none" as const, fontWeight: 600 },
};

const theme = createTheme({
  typography: sharedTypography,
  cssVariables: { colorSchemeSelector: "class" },
  colorSchemes: {
    light: {
      palette: {
        primary: { main: "#005bff" },
        error: { main: "#f91155" },
        success: { main: "#0caf60" },
        background: { default: "#f6f7f9", paper: "#ffffff" },
        text: { primary: "#0f172a", secondary: "#64748b" },
        divider: "#e2e8f0",
      },
    },
    dark: {
      palette: {
        primary: { main: "#3d7dff" },
        error: { main: "#ff3d6e" },
        success: { main: "#2ecc71" },
        background: { default: "#0b1220", paper: "#111a2e" },
        text: { primary: "#e8eefb", secondary: "#8b9bb8" },
        divider: "#22304d",
      },
    },
  },
  shape: { borderRadius: 10 },
  components: {
    MuiButton: { defaultProps: { disableElevation: true } },
  },
});

export default theme;
