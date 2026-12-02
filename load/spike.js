// Spike profile (blueprint §5.1): x5 traffic for 30 s — resilience demo for
// the GIF, pairs with chaos (kill inventory mid-plateau).
//
//   k6 run -e BASE_URL=http://localhost:8090 load/spike.js
import exec from 'k6/execution';
import { sleep } from 'k6';
import { createOrder, browseProduct, pickSku, think } from './helpers.js';

export const options = {
  scenarios: {
    spike: {
      executor: 'ramping-arrival-rate',
      startRate: 40,
      timeUnit: '1s',
      preAllocatedVUs: 100,
      maxVUs: 400,
      stages: [
        { target: 40, duration: '1m' },
        { target: 200, duration: '30s' }, // the spike
        { target: 40, duration: '1m' },   // recovery
      ],
    },
  },
  thresholds: {
    'http_req_duration{scenario:spike}': ['p(99)<300'],
  },
  discardResponseBodies: true,
};

export default function () {
  const vu = exec.scenario.vu.idInTest;
  const iter = exec.scenario.iterationInTest;
  browseProduct(pickSku());
  sleep(think());
  createOrder(vu, iter, [pickSku()]);
  sleep(think());
}
