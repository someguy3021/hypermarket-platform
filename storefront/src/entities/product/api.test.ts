import { afterEach, describe, expect, it, vi } from "vitest";

import { fetchProduct, fetchProductByParam, fetchProducts } from "./api";

// The api module reads the gateway URL at import time; pin it for tests.
process.env.GATEWAY_BASE_URL = "http://gw-test";

const ok = (body: unknown) => ({ ok: true, status: 200, json: () => Promise.resolve(body) });

afterEach(() => vi.restoreAllMocks());

describe("fetchProducts", () => {
  it("requests the default page and parses the listing", async () => {
    const get = vi.fn().mockResolvedValue(ok({ items: [{ sku: "HM-A" }], next_cursor: "c2" }));
    vi.stubGlobal("fetch", get);

    const data = await fetchProducts();
    expect(data.items).toHaveLength(1);
    expect(data.next_cursor).toBe("c2");
    const url = new URL(get.mock.calls[0][0] as string);
    expect(url.pathname).toBe("/api/v1/products");
    expect(url.searchParams.get("limit")).toBe("24");
    expect(url.searchParams.get("boost_first")).toBeNull();
  });

  it("carries the cursor and the boost-first flag", async () => {
    const get = vi.fn().mockResolvedValue(ok({ items: [] }));
    vi.stubGlobal("fetch", get);

    await fetchProducts("tok", { boostFirst: true });
    const url = new URL(get.mock.calls[0][0] as string);
    expect(url.searchParams.get("cursor")).toBe("tok");
    expect(url.searchParams.get("boost_first")).toBe("1");
  });

  it("throws on a gateway failure (the RSC page renders the fallback)", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: false, status: 503 }));
    await expect(fetchProducts()).rejects.toThrow("503");
  });
});

describe("fetchProduct / fetchProductByParam", () => {
  it("returns undefined on 404 (genuine miss → 404 page)", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: false, status: 404 }));
    expect(await fetchProduct("missing-id")).toBeUndefined();
  });

  it("returns null on a gateway failure (degraded → fallback banner)", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: false, status: 503 }));
    expect(await fetchProduct("any")).toBeNull();
  });

  it("resolves the slug-uuid param down to the uuid tail", async () => {
    const get = vi.fn().mockResolvedValue(ok({ sku: "HM-A" }));
    vi.stubGlobal("fetch", get);
    const uuid = "794d59d0-c869-4252-8bd1-f553e86daf0b";
    await fetchProductByParam(`processor-astral-${uuid}`);
    const url = get.mock.calls[0][0] as string;
    expect(url).toContain(`products/${uuid}`);
    // Bare uuids keep working.
    await fetchProductByParam(uuid);
    expect((get.mock.calls[1][0] as string).endsWith(uuid)).toBe(true);
  });
});
