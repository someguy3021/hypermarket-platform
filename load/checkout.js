// Checkout funnel, open model (arrival rate, not VUs).
//
// "Measuring arrival-rate profiles because closed-loop hides p99
// degradation" — blueprint §5.1. The knee is found by the ramp to 400.
//
//   k6 run -e BASE_URL=http://localhost:8090 load/checkout.js
import exec from 'k6/execution';
import { sleep } from 'k6';
import { browseProduct, createOrder, listProducts, pickSku, think, BASE_URL } from './helpers.js';

export const options = {
  scenarios: {
    checkout: {
      executor: 'ramping-arrival-rate',
      startRate: 50,
      timeUnit: '1s',
      preAllocatedVUs: 200,
      maxVUs: 500,
      stages: [
        { target: 50, duration: '1m' },   // warm-up
        { target: 200, duration: '2m' },  // ramp
        { target: 200, duration: '5m' },  // plateau — measure p99 here
        { target: 400, duration: '2m' },  // step — find the knee
        { target: 0, duration: '1m' },    // drain
      ],
    },
  },
  thresholds: {
    // DoD-level bar; tune after the first measured run.
    'http_req_duration{scenario:checkout}': ['p(99)<300'],
    'http_req_failed{scenario:checkout}': ['rate<0.01'],
  },
  discardResponseBodies: true,
};

export function setup() {
  console.log(`load against ${BASE_URL}`);
}

export default function () {
  const vu = exec.scenario.vu.idInTest;
  const iter = exec.scenario.iterationInTest;

  listProducts(24);
  sleep(think());

  const sku = pickSku();
  browseProduct(sku);
  sleep(think());

  createOrder(vu, iter, [sku]);
  sleep(think());
}
