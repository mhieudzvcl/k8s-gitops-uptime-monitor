import http from 'k6/http';
import { check, sleep } from 'k6';

export const options = {
  stages: [
    { duration: '1m', target: 50 },   // Ramp-up
    { duration: '2m', target: 150 },  // Peak load to trigger HPA scale-out
    { duration: '1m', target: 200 },  // Stress phase
    { duration: '1m', target: 0 },    // Ramp-down
  ],
  thresholds: {
    http_req_failed: ['rate<0.01'],   // Error rate < 1%
    http_req_duration: ['p(95)<500'], // P95 latency < 500ms
  },
};

const BASE_URL = __ENV.BASE_URL || 'http://localhost:8080';

export default function () {
  const statusRes = http.get(`${BASE_URL}/api/v1/status`);
  check(statusRes, {
    'status endpoint returns 200': (r) => r.status === 200,
    'status latency < 500ms': (r) => r.timings.duration < 500,
  });

  const targetsRes = http.get(`${BASE_URL}/api/v1/targets`);
  check(targetsRes, {
    'targets endpoint returns 200': (r) => r.status === 200,
  });

  sleep(0.2);
}
