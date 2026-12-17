"use client";

// Client-side collections: favorites, compare list and viewing history.
// Stored in localStorage as full product snapshots — bounded and per-browser;
// server-side identity-bound lists are a later stage. Components read them
// through useCollection (useSyncExternalStore over the hm-collections event),
// so every mutation re-renders the open lists without effects.

import { useSyncExternalStore } from "react";

import type { Product } from "@/entities/product";

export const COLLECTION_KEYS = {
  favorites: "hm_favorites",
  compare: "hm_compare",
  recent: "hm_recent",
} as const;

const LIMITS = { favorites: 50, compare: 4, recent: 12 } as const;
const EMPTY: Product[] = [];

// In-memory mirror of the storage: getSnapshot must return a stable
// reference between writes or React loops.
const cache = new Map<string, Product[]>();

function cacheOf(key: string): Product[] {
  let v = cache.get(key);
  if (!v) {
    try {
      const raw = typeof window === "undefined" ? null : window.localStorage.getItem(key);
      const parsed = raw ? (JSON.parse(raw) as Product[]) : [];
      v = Array.isArray(parsed) ? parsed : [];
    } catch {
      v = [];
    }
    cache.set(key, v);
  }
  return v;
}

function writeKey(key: string, items: Product[]) {
  cache.set(key, items);
  try {
    window.localStorage.setItem(key, JSON.stringify(items));
  } catch {
    // Quota errors are non-fatal: the in-memory list stays the source.
  }
  window.dispatchEvent(new CustomEvent("hm-collections"));
}

function subscribe(callback: () => void) {
  window.addEventListener("hm-collections", callback);
  window.addEventListener("storage", callback);
  return () => {
    window.removeEventListener("hm-collections", callback);
    window.removeEventListener("storage", callback);
  };
}

/** Reactive read of one collection; [] on the server. */
export function useCollection(key: string): Product[] {
  return useSyncExternalStore(subscribe, () => cacheOf(key), () => EMPTY);
}

function keyOf(p: Product): string {
  return p.id;
}

export function toggleFavorite(product: Product): boolean {
  const items = cacheOf(COLLECTION_KEYS.favorites);
  const exists = items.some((x) => keyOf(x) === keyOf(product));
  const next = exists
    ? items.filter((x) => keyOf(x) !== keyOf(product))
    : [{ ...product }, ...items].slice(0, LIMITS.favorites);
  writeKey(COLLECTION_KEYS.favorites, next);
  return !exists;
}

export function toggleCompare(product: Product): "added" | "removed" | "full" {
  const items = cacheOf(COLLECTION_KEYS.compare);
  const exists = items.some((x) => keyOf(x) === keyOf(product));
  if (exists) {
    writeKey(COLLECTION_KEYS.compare, items.filter((x) => keyOf(x) !== keyOf(product)));
    return "removed";
  }
  if (items.length >= LIMITS.compare) {
    return "full";
  }
  writeKey(COLLECTION_KEYS.compare, [{ ...product }, ...items]);
  return "added";
}

export function trackRecent(product: Product) {
  const items = cacheOf(COLLECTION_KEYS.recent).filter((x) => keyOf(x) !== keyOf(product));
  writeKey(COLLECTION_KEYS.recent, [{ ...product }, ...items].slice(0, LIMITS.recent));
}
