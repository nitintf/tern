// k6 load test for the redirect service. Run it with make:
//
//   make loadtest-seed N=10000            # once: insert links lt-0..lt-9999
//   make loadtest VUS=50 DURATION=30s     # the redirect service must be running
//
// Traffic is skewed the way real clicks are: a few links get most of the
// requests. MISS_RATE of requests ask for codes that don't exist, which
// exercises the cached "not found" answers.
import http from 'k6/http';
import { check } from 'k6';
import { Counter } from 'k6/metrics';

const BASE = __ENV.BASE || 'http://host.docker.internal:8081';
const CODES = parseInt(__ENV.CODES || '10000', 10);
const MISS_RATE = parseFloat(__ENV.MISS_RATE || '0.05');
// Higher SKEW sends more traffic to the first codes: with 3, about half
// of all requests go to the top 10% of links.
const SKEW = parseFloat(__ENV.SKEW || '3');

export const options = {
  vus: parseInt(__ENV.VUS || '50', 10),
  duration: __ENV.DURATION || '30s',
  // Count the 302 itself; never follow it to example.com.
  maxRedirects: 0,
  // Keep-alive, like a CDN's connections to its origin.
  noConnectionReuse: false,
  summaryTrendStats: ['avg', 'p(50)', 'p(95)', 'p(99)', 'max'],
  thresholds: {
    http_req_failed: ['rate<0.01'],
    checks: ['rate>0.99'],
  },
};

// 302 and 404 are both right answers here, not failures.
http.setResponseCallback(http.expectedStatuses(302, 404));

// Which layer answered, from the X-Tern-Cache header.
const answeredBy = {
  memory: new Counter('answered_by_memory'),
  redis: new Counter('answered_by_redis'),
  postgres: new Counter('answered_by_postgres'),
};

export default function () {
  const miss = Math.random() < MISS_RATE;
  const code = miss
    ? `nx-${Math.floor(Math.random() * 1e6)}`
    : `lt-${Math.floor(CODES * Math.pow(Math.random(), SKEW))}`;

  const res = http.get(`${BASE}/${code}`, { tags: { name: miss ? 'missing' : 'link' } });
  check(res, {
    'right status': (r) => r.status === (miss ? 404 : 302),
    'right location': (r) => miss || r.headers['Location'] === `https://example.com/loadtest/${code.slice(3)}`,
  });
  const by = answeredBy[res.headers['X-Tern-Cache']];
  if (by) by.add(1);
}
