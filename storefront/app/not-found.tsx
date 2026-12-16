import Link from "next/link";

export default function NotFound() {
  return (
    <div className="mx-auto max-w-xl py-20 text-center">
      <h1 className="text-2xl font-black">404 — страница не найдена</h1>
      <p className="mt-2 text-sm text-slate-500">
        Возможно, товар сняли с продажи или ссылка устарела.
      </p>
      <div className="mt-6 flex justify-center gap-3">
        <Link
          href="/"
          className="rounded-lg bg-[#005bff] px-4 py-2 text-sm font-semibold text-white hover:opacity-90"
        >
          На главную
        </Link>
        <Link
          href="/search"
          className="rounded-lg border border-slate-200 px-4 py-2 text-sm text-slate-600 hover:border-[#005bff] hover:text-[#005bff]"
        >
          В каталог
        </Link>
      </div>
    </div>
  );
}
