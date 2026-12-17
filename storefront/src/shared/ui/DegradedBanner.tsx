import Alert from "@mui/material/Alert";

export function DegradedBanner({ children }: { children: React.ReactNode }) {
  return <Alert severity="warning">{children}</Alert>;
}
