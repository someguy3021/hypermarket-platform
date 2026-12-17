"use client";

// Client boundary that hosts the MUI runtime for the App Router: the Emotion
// cache is hydrated on the server (no FOUC) and the light/dark theme is
// shared by every component in the tree. The color scheme class on <html> is
// set by an inline pre-hydration script in the root layout.
import { AppRouterCacheProvider } from "@mui/material-nextjs/v15-appRouter";
import CssBaseline from "@mui/material/CssBaseline";
import { ThemeProvider } from "@mui/material/styles";

import theme from "@/app/theme";

export function Providers({ children }: { children: React.ReactNode }) {
  return (
    <AppRouterCacheProvider options={{ key: "mui" }}>
      <ThemeProvider theme={theme}>
        <CssBaseline enableColorScheme />
        {children}
      </ThemeProvider>
    </AppRouterCacheProvider>
  );
}
