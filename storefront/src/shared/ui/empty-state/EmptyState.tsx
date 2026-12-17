import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Typography from "@mui/material/Typography";
import NextLink from "next/link";
import type { ReactNode } from "react";

// Shared empty-state block: big muted icon, message and an optional CTA.
export function EmptyState({
  icon,
  title,
  text,
  action,
}: {
  icon: ReactNode;
  title: string;
  text?: string;
  action?: { label: string; href: string };
}) {
  return (
    <Box
      sx={{
        textAlign: "center",
        py: { xs: 6, md: 10 },
        px: 2,
        display: "flex",
        flexDirection: "column",
        alignItems: "center",
        gap: 1,
      }}
    >
      <Box sx={{ color: "text.disabled" }}>{icon}</Box>
      <Typography variant="h6" sx={{ fontWeight: 700, mt: 1 }}>
        {title}
      </Typography>
      {text ? (
        <Typography variant="body2" color="text.secondary" sx={{ maxWidth: 420 }}>
          {text}
        </Typography>
      ) : null}
      {action ? (
        <Button component={NextLink} href={action.href} variant="contained" sx={{ mt: 2 }}>
          {action.label}
        </Button>
      ) : null}
    </Box>
  );
}
