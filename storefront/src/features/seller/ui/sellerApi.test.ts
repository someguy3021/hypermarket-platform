import { beforeEach, describe, expect, it, vi } from "vitest";

import { authHeaders, sellerGet } from "./useSellerApi";

describe("authHeaders", () => {
  beforeEach(() => {
    localStorage.clear();
  });

  it("sends no Authorization without a token", () => {
    expect(authHeaders()).toEqual({});
  });

  it("attaches the bearer token from hm_access", () => {
    localStorage.setItem("hm_access", "tok-1");
    expect(authHeaders()).toEqual({ Authorization: "Bearer tok-1" });
  });

  it("adds the JSON content type when asked", () => {
    localStorage.setItem("hm_access", "tok-1");
    expect(authHeaders("application/json")).toEqual({
      "Content-Type": "application/json",
      Authorization: "Bearer tok-1",
    });
  });
});

describe("sellerGet", () => {
  beforeEach(() => {
    localStorage.clear();
    vi.restoreAllMocks();
  });

  it("returns parsed JSON on 200", async () => {
    localStorage.setItem("hm_access", "tok-1");
    const fetchMock = vi.fn().mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({ merchant: { id: "m-1" } }),
    });
    vi.stubGlobal("fetch", fetchMock);

    const data = await sellerGet<{ merchant: { id: string } }>("/api/v1/seller/merchant");
    expect(data.merchant.id).toBe("m-1");
    // The JWT rides along.
    const [, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect((init.headers as Record<string, string>).Authorization).toBe("Bearer tok-1");
  });

  it("throws with the gateway status on failure", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue({ ok: false, status: 403, json: () => Promise.resolve({}) }),
    );
    await expect(sellerGet("/api/v1/seller/merchant")).rejects.toThrow("gateway 403");
  });
});
