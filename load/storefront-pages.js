// Storefront pages through the edge: the SSR chain a real browser walks
// (edge -> storefront RSC -> gateway -> catalog). This is the M4 chaos
// scenario: kill the sticky storefront replica mid-run and watch the
// edge re-pin to the survivor from the edge access log + k6 numbers.
//
//   k6 run -e BASE_URL=http://localhost:3000 load/storefront-pages.js
import http from 'k6/http';
import { sleep } from 'k6';
import { fetchUniverse, pickProduct, BASE_URL } from './helpers.js';

export const options = {
  scenarios: {
    pages: {
      executor: 'constant-arrival-rate',
      rate: 60,
      timeUnit: '1s',
      duration: '3m',
      preAllocatedVUs: 60,
      maxVUs: 120,
    },
  },
  thresholds: {
    'http_req_failed{scenario:pages}': ['rate<0.02'],
    'http_req_duration{scenario:pages}': ['p(99)<2000'],
  },
};

export function setup() {
  return fetchUniverse();
}

export default function (universe) {
  http.get(`${BASE_URL}/`);
  http.get(`${BASE_URL}/product/${pickProduct(universe).id}`);
  sleep(0.05);
}
