"use client";

// Shared seller-API helpers for the cabinet pages: JWT auth headers and
// the JSON fetch wrapper.
export function authHeaders(contentType?: string): Record<string, string> {
  const headers: Record<string, string> = {};
  if (contentType) {
    headers["Content-Type"] = contentType;
  }
  const token = localStorage.getItem("hm_access");
  if (token) {
    headers["Authorization"] = `Bearer ${token}`;
  }
  return headers;
}

export async function sellerGet<T>(path: string): Promise<T> {
  const res = await fetch(path, { headers: authHeaders() });
  if (!res.ok) {
    throw new Error(`${path}: gateway ${res.status}`);
  }
  return (await res.json()) as T;
}
