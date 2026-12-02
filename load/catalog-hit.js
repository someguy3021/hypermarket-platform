// Catalog read load aimed at the cache-stampede experiment (blueprint §5):
// steady arrival rate hammering a couple of hot product pages.
//
//   k6 run -e BASE_URL=http://localhost:8090 load/catalog-hit.js
import exec from 'k6/execution';
import { sleep } from 'k6';
import { browseProduct, listProducts, pickSku, think, BASE_URL } from './helpers.js';

export const options = {
  scenarios: {
    browse: {
      executor: 'ramping-arrival-rate',
      startRate: 100,
      timeUnit: '1s',
      preAllocatedVUs: 100,
      maxVUs: 400,
      stages: [
        { target: 100, duration: '30s' },
        { target: 1000, duration: '2m' }, // step into the hot path
        { target: 1000, duration: '3m' }, // hold — watch PG connections
        { target: 0, duration: '30s' },
      ],
    },
  },
  thresholds: {
    'http_req_duration{scenario:browse}': ['p(99)<100'],
  },
  discardResponseBodies: true,
};

export default function () {
  listProducts(24);
  browseProduct(pickSku());
  sleep(think());
}
