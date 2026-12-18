import { describe, expect, it } from "vitest";

import { formatPrice, hueFromString } from "./money";

// ru-RU groups thousands with NBSP (U+00A0); normalize for assertions.
const shown = (price: { minor_units: number; currency: string }): string =>
  formatPrice(price).replace(/ /g, " ");

describe("formatPrice", () => {
  it("renders minor units as rubles with the ru-RU thousands separator", () => {
    expect(shown({ minor_units: 149900, currency: "RUB" })).toBe("1 499 ₽");
    expect(shown({ minor_units: 100, currency: "RUB" })).toBe("1 ₽");
    expect(shown({ minor_units: 0, currency: "RUB" })).toBe("0 ₽");
    expect(shown({ minor_units: 5667000, currency: "RUB" })).toBe("56 670 ₽");
  });

  it("rounds kopecks in display (money math stays in minor units)", () => {
    // 1499.90 → 1 500 (Intl half-up rounding), never a truncated 1 499.
    expect(shown({ minor_units: 149990, currency: "RUB" })).toBe("1 500 ₽");
    expect(shown({ minor_units: 189050, currency: "RUB" })).toBe("1 891 ₽");
  });

  it("respects the currency code", () => {
    expect(shown({ minor_units: 500, currency: "USD" })).toContain("$");
  });

  it("falls back to RUB on an empty code", () => {
    expect(shown({ minor_units: 990, currency: "" })).toContain("₽");
  });
});

describe("hueFromString", () => {
  it("is deterministic: the same SKU always maps to the same hue", () => {
    for (let i = 0; i < 20; i++) {
      expect(hueFromString("HM-CPU-001")).toBe(hueFromString("HM-CPU-001"));
    }
  });

  it("always lands in the 0..359 range for a wide SKU sample", () => {
    for (let i = 0; i < 500; i++) {
      const hue = hueFromString(`HM-SKU-${i}`);
      expect(hue).toBeGreaterThanOrEqual(0);
      expect(hue).toBeLessThan(360);
    }
  });

  it("distributes across hues (not everything in one bucket)", () => {
    const hues = new Set<number>();
    for (let i = 0; i < 100; i++) {
      hues.add(hueFromString(`HM-SKU-${i}`));
    }
    // A degenerate hash would collapse to a handful of buckets.
    expect(hues.size).toBeGreaterThan(50);
  });
});
