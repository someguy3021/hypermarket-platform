export type Money = { minor_units: number; currency: string };

/** Minor units (kopecks) → human price, e.g. 149990 → "1 499 ₽". */
export function formatPrice(price: Money): string {
  return new Intl.NumberFormat("ru-RU", {
    style: "currency",
    currency: price.currency || "RUB",
    maximumFractionDigits: 0,
  }).format(price.minor_units / 100);
}

/** Deterministic hue from a string — stable gradient per SKU. */
export function hueFromString(s: string): number {
  let hash = 0;
  for (let i = 0; i < s.length; i++) {
    hash = (hash * 31 + s.charCodeAt(i)) | 0;
  }
  return Math.abs(hash) % 360;
}
