// Catalog read load aimed at the cache-stampede experiment (blueprint §5):
// steady arrival rate hammering a couple of hot product pages.
//
//   k6 run -e BASE_URL=http://localhost:8090 load/catalog-hit.js
import { sleep } from 'k6';
import { browseProduct, fetchUniverse, listProducts, pickProduct, thinkHammer } from './helpers.js';

export const options = {
  scenarios: {
    browse: {
      executor: 'ramping-arrival-rate',
      startRate: 100,
      timeUnit: '1s',
      preAllocatedVUs: 200,
      maxVUs: 300,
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
};

export function setup() {
  return fetchUniverse();
}

export default function (universe) {
  listProducts(24);
  browseProduct(pickProduct(universe));
  sleep(thinkHammer());
}
