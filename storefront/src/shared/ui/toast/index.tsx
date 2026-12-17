"use client";

// App-wide snackbar toasts: any client component calls useToast()(text) and
// the message shows as a filled Alert above the mobile tab bar.
import Alert from "@mui/material/Alert";
import Snackbar from "@mui/material/Snackbar";
import { createContext, useCallback, useContext, useState } from "react";

type Severity = "success" | "error" | "info" | "warning";
type Toast = { id: number; text: string; severity: Severity };

const ToastContext = createContext<(text: string, severity?: Severity) => void>(
  () => {},
);

// eslint-disable-next-line react-refresh/only-export-components
export const useToast = () => useContext(ToastContext);

export function ToastProvider({ children }: { children: React.ReactNode }) {
  const [toasts, setToasts] = useState<Toast[]>([]);

  const push = useCallback(
    (text: string, severity: Severity = "success") => {
      const id = Date.now() + Math.random();
      setToasts((t) => [...t.slice(-2), { id, text, severity }]);
      setTimeout(() => setToasts((t) => t.filter((x) => x.id !== id)), 3500);
    },
    [],
  );

  return (
    <ToastContext.Provider value={push}>
      {children}
      {toasts.map((t, i) => (
        <Snackbar
          key={t.id}
          open
          anchorOrigin={{ vertical: "bottom", horizontal: "center" }}
          sx={{ bottom: { xs: 92 + i * 56, sm: 24 + i * 56 } }}
        >
          <Alert variant="filled" severity={t.severity}>
            {t.text}
          </Alert>
        </Snackbar>
      ))}
    </ToastContext.Provider>
  );
}
