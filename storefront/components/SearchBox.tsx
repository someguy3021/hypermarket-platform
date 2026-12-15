"use client";

/** Header search box: submits GET /search — no JS state, the page is RSC. */

export function SearchBox({ initialQuery = "" }: { initialQuery?: string }) {
  return (
    <form action="/search" method="GET" className="flex-1">
      <input
        type="text"
        name="q"
        defaultValue={initialQuery}
        className="w-full rounded-lg px-4 py-2 text-sm text-slate-800 outline-none placeholder:text-slate-400"
        placeholder="Найти на Hypermarket"
      />
    </form>
  );
}
