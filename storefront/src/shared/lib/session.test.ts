import { beforeEach, describe, expect, it } from "vitest";

import { getSessionId } from "./session";

describe("getSessionId", () => {
  beforeEach(() => {
    localStorage.clear();
  });

  it("creates and persists a session id", () => {
    const id = getSessionId();
    expect(id).not.toBe("");
    expect(localStorage.getItem("hm_session_id")).toBe(id);
  });

  it("is stable across calls and page loads", () => {
    const first = getSessionId();
    expect(getSessionId()).toBe(first);
  });

  it("keeps a pre-seeded session id (e2e seeding contract)", () => {
    localStorage.setItem("hm_session_id", "seeded-session");
    expect(getSessionId()).toBe("seeded-session");
  });
});
