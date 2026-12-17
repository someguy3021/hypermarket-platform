"use client";

import DarkModeIcon from "@mui/icons-material/DarkMode";
import LightModeIcon from "@mui/icons-material/LightMode";
import IconButton from "@mui/material/IconButton";
import { useColorScheme } from "@mui/material/styles";

// Light/dark switch. The pre-hydration script in the root layout reads the
// same localStorage key, so the first paint already matches the choice.
export function ThemeToggle() {
  const { mode, setMode, systemMode } = useColorScheme();
  const resolved = mode === "system" ? systemMode : mode;
  const isDark = resolved === "dark";

  return (
    <IconButton
      color="inherit"
      aria-label={isDark ? "Включить светлую тему" : "Включить тёмную тему"}
      onClick={() => {
        const next = isDark ? "light" : "dark";
        window.localStorage.setItem("hm-theme", next);
        setMode(next);
      }}
    >
      {isDark ? <LightModeIcon /> : <DarkModeIcon />}
    </IconButton>
  );
}
