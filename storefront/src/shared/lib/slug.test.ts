import { describe, expect, it } from "vitest";

import { makeSlug, productHref, productIdFromParam } from "./slug";

describe("makeSlug", () => {
  it("transliterates RU titles into latin slugs", () => {
    expect(makeSlug("Процессор Astral R7")).toBe("processor-astral-r7");
    expect(makeSlug("Коврик для ванной AquaStep")).toBe("kovrik-dlya-vannoy-aquastep");
  });

  it("collapses punctuation into single dashes and trims edges", () => {
    expect(makeSlug("Ноутбук, 15\" -- (2026)")).toBe("noutbuk-15-2026");
  });

  it("cuts long titles at a word boundary under 60 chars", () => {
    const long = makeSlug("Очень длинное название товара который точно не влезет в урл целиком и должен быть обрезан по границе слова");
    expect(long.length).toBeLessThanOrEqual(60);
    expect(long.endsWith("-")).toBe(false);
  });
});

describe("productIdFromParam", () => {
  const uuid = "794d59d0-c869-4252-8bd1-f553e86daf0b";

  it("extracts the uuid tail from a slug param", () => {
    expect(productIdFromParam(`processor-astral-r7-${uuid}`)).toBe(uuid);
  });

  it("passes a bare uuid through", () => {
    expect(productIdFromParam(uuid)).toBe(uuid);
  });
});

describe("productHref", () => {
  const uuid = "794d59d0-c869-4252-8bd1-f553e86daf0b";

  it("builds the slug-uuid param the product page resolves", () => {
    expect(productHref(uuid, "Процессор Astral")).toBe(`/product/processor-astral-${uuid}`);
    expect(productIdFromParam(productHref(uuid, "Процессор Astral").replace("/product/", ""))).toBe(uuid);
  });
});
