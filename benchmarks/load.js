import http from 'k6/http';

export const options = {
  discardResponseBodies: true,
  summaryTrendStats: ['med', 'p(95)', 'p(99)'],
};

const base = __ENV.MODE === 'direct' ? 'http://catalog:9001' : 'http://gateway:8080';

export default function () {
  http.get(base + '/api/catalog', { timeout: '5s' });
}

export function handleSummary(data) {
  const m = data.metrics;
  const latency = m.http_req_duration.values;
  return { stdout: JSON.stringify({
    requests: m.http_reqs.values.count,
    rps: m.http_reqs.values.rate,
    p50: latency.med,
    p95: latency['p(95)'],
    p99: latency['p(99)'],
    errorRate: m.http_req_failed.values.rate,
  }) + '\n' };
}
