import type { Metadata } from "next";
import Link from "next/link";
import { ChatWidget } from "@/components/ChatWidget";
import "./globals.css";

export const metadata: Metadata = {
  title: "Hypermarket — интернет-магазин",
  description:
    "Учебный маркетплейс: Go-микросервисы, gRPC, Kubernetes. Демо-данные.",
};

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html lang="ru">
      <body className="min-h-screen bg-slate-50 text-slate-900 antialiased">
        <header className="bg-[#005bff] text-white">
          <div className="mx-auto flex max-w-6xl items-center gap-4 px-4 py-3">
            <Link href="/" className="text-xl font-black tracking-tight">
              Hypermarket
            </Link>
            <div className="flex-1">
              {/* Search arrives with the FTS stage; the shell is in place. */}
              <input
                type="text"
                className="w-full rounded-lg px-4 py-2 text-sm text-slate-800 outline-none placeholder:text-slate-400"
                placeholder="Найти на Hypermarket"
                disabled
              />
            </div>
            <Link
              href="/cart"
              className="rounded-lg bg-white/15 px-4 py-2 text-sm font-medium transition hover:bg-white/25"
            >
              Корзина
            </Link>
          </div>
        </header>
        <main className="mx-auto max-w-6xl px-4 py-6">{children}</main>
        <footer className="mx-auto max-w-6xl px-4 py-10 text-xs text-slate-400">
          Учебный проект, вдохновлённый публичными материалами Ozon Tech.
          Все товары и цены — демонстрационные.
        </footer>
        {/* AI-консультант (roadmap stage E4): плавающий чат на всех страницах. */}
        <ChatWidget />
      </body>
    </html>
  );
}
