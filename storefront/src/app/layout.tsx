import type { Metadata } from "next";
import { Inter } from "next/font/google";
import { Providers } from "@/app/providers";
import { AppShell } from "@/app/shell/AppShell";
import { ToastProvider } from "@/shared/ui/toast";
import "./globals.css";

const inter = Inter({
  subsets: ["latin", "cyrillic"],
  variable: "--font-inter",
  display: "swap",
});

export const metadata: Metadata = {
  metadataBase: new URL(process.env.NEXT_PUBLIC_SITE_URL ?? "http://localhost:3000"),
  title: {
    default: "Hypermarket — интернет-магазин",
    template: "%s",
  },
  description:
    "Учебный маркетплейс: Go-микросервисы, gRPC, Kubernetes. Демо-данные.",
  openGraph: {
    siteName: "Hypermarket",
    type: "website",
    locale: "ru_RU",
  },
};

// Set the color-scheme class before hydration so the first paint already
// matches the stored theme choice (no flash of the wrong theme).
const themeInitScript = `(function(){try{var t=localStorage.getItem("hm-theme");var d=t?t==="dark":window.matchMedia("(prefers-color-scheme: dark)").matches;var el=document.documentElement;el.classList.add(d?"dark":"light");el.style.colorScheme=d?"dark":"light";}catch(e){}})();`;

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html lang="ru" className={inter.variable} suppressHydrationWarning>
      <head>
        <script dangerouslySetInnerHTML={{ __html: themeInitScript }} />
      </head>
      <body className="antialiased">
        <Providers>
          <ToastProvider>
            <AppShell>{children}</AppShell>
          </ToastProvider>
        </Providers>
      </body>
    </html>
  );
}
