// Soak profile (blueprint §5.1): moderate load for a long stretch to catch
// leaks and slow degradation. Run for 1–2 h before publishing numbers.
//
//   k6 run -e BASE_URL=http://localhost:8090 -e SOAK_MINUTES=90 load/soak.js
import exec from 'k6/execution';
import { sleep } from 'k6';
import { browseProduct, createOrder, fetchUniverse, listProducts, pickProduct, think } from './helpers.js';

const minutes = Number(__ENV.SOAK_MINUTES || 90);

export const options = {
  scenarios: {
    soak: {
      executor: 'constant-arrival-rate',
      rate: 80,
      timeUnit: '1s',
      duration: `${minutes}m`,
      preAllocatedVUs: 100,
      maxVUs: 200,
    },
  },
  thresholds: {
    'http_req_duration{scenario:soak}': ['p(99)<300'],
  },
};

export function setup() {
  return fetchUniverse();
}

export default function (universe) {
  const vu = exec.vu.idInTest;
  const iter = exec.scenario.iterationInTest;
  listProducts(24);
  browseProduct(pickProduct(universe));
  sleep(think());
  createOrder(vu, iter, [pickProduct(universe).sku]);
  sleep(think());
}
