"use client";

// Client-side collections: favorites, compare list and viewing history.
// Stored in localStorage as full product snapshots — bounded and per-browser;
// server-side identity-bound lists are a later stage. The guards keep SSR
// and malformed storage from crashing the caller.

import type { Product } from "@/entities/product";

const FAV_KEY = "hm_favorites";
const CMP_KEY = "hm_compare";
const RECENT_KEY = "hm_recent";

const LIMITS = { favorites: 50, compare: 4, recent: 12 } as const;

function read(key: string): Product[] {
  if (typeof window === "undefined") return [];
  try {
    const raw = window.localStorage.getItem(key);
    const parsed = raw ? (JSON.parse(raw) as Product[]) : [];
    return Array.isArray(parsed) ? parsed : [];
  } catch {
    return [];
  }
}

function write(key: string, items: Product[]) {
  try {
    window.localStorage.setItem(key, JSON.stringify(items));
    window.dispatchEvent(new CustomEvent("hm-collections"));
  } catch {
    // Quota errors are non-fatal: the list simply stays shorter.
  }
}

function keyOf(p: Product): string {
  return p.id;
}

export function getFavorites(): Product[] {
  return read(FAV_KEY);
}

export function toggleFavorite(product: Product): boolean {
  const items = read(FAV_KEY);
  const exists = items.some((x) => keyOf(x) === keyOf(product));
  const next = exists
    ? items.filter((x) => keyOf(x) !== keyOf(product))
    : [{ ...product }, ...items].slice(0, LIMITS.favorites);
  write(FAV_KEY, next);
  return !exists;
}

export function isFavorite(id: string): boolean {
  return read(FAV_KEY).some((x) => keyOf(x) === id);
}

export function getCompare(): Product[] {
  return read(CMP_KEY);
}

export function toggleCompare(product: Product): "added" | "removed" | "full" {
  const items = read(CMP_KEY);
  const exists = items.some((x) => keyOf(x) === keyOf(product));
  if (exists) {
    write(CMP_KEY, items.filter((x) => keyOf(x) !== keyOf(product)));
    return "removed";
  }
  if (items.length >= LIMITS.compare) {
    return "full";
  }
  write(CMP_KEY, [{ ...product }, ...items]);
  return "added";
}

export function getRecent(): Product[] {
  return read(RECENT_KEY);
}

export function trackRecent(product: Product) {
  const items = read(RECENT_KEY).filter((x) => keyOf(x) !== keyOf(product));
  write(RECENT_KEY, [{ ...product }, ...items].slice(0, LIMITS.recent));
}
