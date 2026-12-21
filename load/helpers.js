// Shared helpers for the load scenarios.
//
// Load runs on the HOST, not inside the cluster (see blueprint §5.1):
// measuring from inside would pit the generator against the system under
// test for the same CPU.
import http from 'k6/http';

export const BASE_URL = __ENV.BASE_URL || 'http://localhost:8090';

// Zipf-ish product mix: ~20% of traffic lands on 1–2 hot SKUs — exactly the
// cache-stampede scenario (blueprint §5). The universe comes from the live
// catalog at setup() time: a hardcoded SKU list already drifted from the
// demo seed once (the HM-AU/HM-SP lines vanished; every browse got a 404).
const PREFERRED_HOT_SKUS = ['HM-CPU-001', 'HM-GPU-001'];

// fetchUniverse loads the product mix once per test (k6 setup()) and picks
// the hot pair deterministically. Each item carries { id, sku }: cards are
// browsed by id, orders are placed by SKU.
export function fetchUniverse() {
  const res = http.get(`${BASE_URL}/api/v1/products?limit=100`);
  if (res.status !== 200) {
    throw new Error(`universe load failed: gateway responded ${res.status}`);
  }
  const items = (res.json('items') || []).slice().sort((a, b) =>
    a.sku < b.sku ? -1 : a.sku > b.sku ? 1 : 0,
  );
  if (items.length < 2) {
    throw new Error('catalog has fewer than 2 products — seed demo data first');
  }
  const hot = items.filter((p) => PREFERRED_HOT_SKUS.includes(p.sku));
  return { items, hot: hot.length >= 2 ? hot : items.slice(0, 2) };
}

// pickProduct: 20% hot, 80% uniform over the rest (per blueprint §5).
export function pickProduct(universe) {
  if (Math.random() < 0.2) {
    return universe.hot[Math.floor(Math.random() * universe.hot.length)];
  }
  return universe.items[Math.floor(Math.random() * universe.items.length)];
}

// browseProduct opens the product card the way the storefront does: the
// gateway resolves cards by product id (uuid), not by SKU.
export function browseProduct(product) {
  return http.get(`${BASE_URL}/api/v1/products/${product.id}`);
}

export function listProducts(limit) {
  return http.get(`${BASE_URL}/api/v1/products?limit=${limit}`);
}

// Think time between funnel steps, 0.5–2 s per blueprint §5.1.
export function think() {
  return 0.5 + Math.random() * 1.5;
}

// thinkHammer is the near-zero pause for hot-path hammer scenarios
// (catalog-hit): a "couple of hot pages" at 1000 iterations/s needs short
// iterations, or the VU pool — not the system under test — becomes the
// bottleneck (first baseline pass: 400 VUs ceiling capped arrivals at ~270
// iterations/s).
export function thinkHammer() {
  return 0.05 + Math.random() * 0.1;
}

// Unique idempotency key per logical order (retries reuse the key).
export function idempotencyKey(vu, iter) {
  return `k6-${vu}-${iter}-${Date.now()}`;
}

// createOrder stays SKU-based: the cart/checkout API is keyed by SKU.
export function createOrder(vu, iter, skus) {
  const items = skus.map((sku) => ({ sku, quantity: 1 }));
  return http.post(
    `${BASE_URL}/api/v1/orders`,
    JSON.stringify({
      user_id: `k6-user-${vu}`,
      idempotency_key: idempotencyKey(vu, iter),
      items,
    }),
    { headers: { 'Content-Type': 'application/json' } },
  );
}
