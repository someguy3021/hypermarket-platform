import type { Metadata } from "next";
import { Inter } from "next/font/google";
import Box from "@mui/material/Box";
import Container from "@mui/material/Container";
import { ChatWidget } from "@/features/assistant-chat";
import { AppHeader } from "@/widgets/app-header/ui/AppHeader";
import { AppFooter } from "@/widgets/app-footer/ui/AppFooter";
import { MobileNav } from "@/widgets/mobile-nav/ui/MobileNav";
import { Providers } from "@/app/providers";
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
      <body className="min-h-screen antialiased">
        <Providers>
          <ToastProvider>
            <AppHeader />
            <Container
              component="main"
              maxWidth="lg"
              sx={{ py: { xs: 2, md: 3 }, pb: { xs: 10, md: 3 } }}
            >
              {children}
            </Container>
            <AppFooter />
            {/* Spacer so the fixed mobile tab bar never covers the footer. */}
            <Box sx={{ height: { xs: 64, md: 0 } }} />
            {/* AI-консультант (roadmap stage E4): плавающий чат на всех страницах. */}
            <ChatWidget />
            <MobileNav />
          </ToastProvider>
        </Providers>
      </body>
    </html>
  );
}
