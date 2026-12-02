"use client";

// Anonymous cart session, stable across page loads (replaced by a real
// identity once the auth service is wired into the storefront).
const KEY = "hm_session_id";

export function getSessionId(): string {
  if (typeof window === "undefined") return "";
  let id = window.localStorage.getItem(KEY);
  if (!id) {
    id = crypto.randomUUID();
    window.localStorage.setItem(KEY, id);
  }
  return id;
}
