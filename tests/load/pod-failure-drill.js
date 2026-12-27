import http from 'k6/http';
import { check, sleep } from 'k6';

// Continuous steady load used during Pod Termination Chaos Drills
// to verify 0% dropped requests with PDB + ReadinessProbe + Graceful Shutdown.
export const options = {
  vus: 40,
  duration: '3m',
  thresholds: {
    http_req_failed: ['rate==0'],     // Zero dropped requests expected
    http_req_duration: ['p(95)<400'], // P95 latency remains under 400ms
  },
};

const BASE_URL = __ENV.BASE_URL || 'http://localhost:8080';

export default function () {
  const res = http.get(`${BASE_URL}/api/v1/status`);
  check(res, {
    'zero-downtime HTTP 200': (r) => r.status === 200,
  });
  sleep(0.1);
}
