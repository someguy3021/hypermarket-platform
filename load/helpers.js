// Shared helpers for the load scenarios.
//
// Load runs on the HOST, not inside the cluster (see blueprint §5.1):
// measuring from inside would pit the generator against the system under
// test for the same CPU.
import http from 'k6/http';

export const BASE_URL = __ENV.BASE_URL || 'http://localhost:8090';

// Zipf-ish SKU distribution: ~20% of traffic lands on 1–2 hot SKUs, which
// is exactly the cache-stampede scenario (blueprint §5).
const HOT_SKUS = ['HM-AU-005', 'HM-SP-004']; // 3 and 1 units in stock
const TAIL_SKUS = [
  'HM-SP-001', 'HM-SP-002', 'HM-SP-005', 'HM-SP-006',
  'HM-NB-001', 'HM-NB-002', 'HM-NB-003',
  'HM-AU-001', 'HM-AU-002', 'HM-AU-003',
  'HM-TV-001', 'HM-TV-002', 'HM-TV-003',
  'HM-BT-001', 'HM-BT-002', 'HM-BT-005',
  'HM-HD-001', 'HM-HD-002',
  'HM-BK-001', 'HM-BK-002', 'HM-BK-003', 'HM-BK-004',
];

export function pickSku() {
  // 20% hot, 80% uniform tail.
  if (Math.random() < 0.2) {
    return HOT_SKUS[Math.floor(Math.random() * HOT_SKUS.length)];
  }
  return TAIL_SKUS[Math.floor(Math.random() * TAIL_SKUS.length)];
}

// Think time between funnel steps, 0.5–2 s per blueprint §5.1.
export function think() {
  return 0.5 + Math.random() * 1.5;
}

// Unique idempotency key per logical order (retries reuse the key).
export function idempotencyKey(vu, iter) {
  return `k6-${vu}-${iter}-${Date.now()}`;
}

export function browseProduct(sku) {
  return http.get(`${BASE_URL}/api/v1/products/${sku}`);
}

export function listProducts(limit) {
  return http.get(`${BASE_URL}/api/v1/products?limit=${limit}`);
}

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
