# Post-Mortem 001: `monitor-api` OOMKilled & Elevated 5xx During Traffic Burst

| Field | Details |
| :--- | :--- |
| **Incident ID** | INC-2026-001 |
| **Date** | 2026-12-27 |
| **Severity** | SEV-2 (Partial Service Degradation) |
| **Duration** | 11 minutes (14:04 UTC – 14:15 UTC) |
| **Author** | Platform / SRE Team |
| **Status** | Resolved & Action Items Tracked |

---

## 1. Executive Summary
During a high-concurrency `k6` stress test (250 VUs hitting `GET /api/v1/status`), two `monitor-api` pods experienced `OOMKilled` (exit code `137`) after Redis cache invalidation triggered simultaneous uncached PostgreSQL aggregation queries. Alertmanager detected the 5xx error spike and container restart loop within 2 minutes and notified Telegram. Mitigation was completed by restoring Redis cache TTL protection and tuning container memory limits alongside HPA scale-out thresholds.

## 2. Impact
- **User Impact:** 3.4% of requests to `GET /api/v1/status` returned HTTP `503` / `500` for 4 minutes while Kubernetes restarted terminated pods.
- **Data Integrity:** Zero data loss; `probe-worker` continued recording uptime checks without interruption.
- **SLO Budget Consumed:** ~8% of monthly 99.9% availability error budget.

## 3. Detection & Timeline (UTC)
- **14:02** — `k6` load test ramped up from 50 VUs to 250 VUs (`~320 RPS`).
- **14:04** — Redis status cache expired under burst load; cache stampede drove PostgreSQL connection pool usage to 100% (`25/25`) and spiked pod RSS memory past `256Mi`.
- **14:05** — Linux OOM killer terminated `monitor-api-7f8b9c-x2k9m` with exit code `137`.
- **14:06** — Prometheus alert `PulseGuardHighMemorySaturation` fired (`> 85%` memory limit).
- **14:07** — Prometheus alert `MonitorApiHighErrorRate` (`> 2%` 5xx) triggered Telegram critical alert.
- **14:09** — On-call engineer inspected Loki JSON logs filtered by `status >= 500`, pivoted via `trace_id` into Grafana Tempo, and identified DB query queuing inside `GetStatusOverview`.
- **14:11** — HPA scaled `monitor-api` from 2 -> 5 replicas; Redis cache repopulated, stabilizing latency.
- **14:15** — 5xx error rate dropped to `0.00%`, P95 latency returned to `< 95ms`; incident marked resolved.

## 4. Root Cause Analysis (5 Whys)
1. **Why did HTTP 5xx errors spike?** Two `monitor-api` pods were killed with `OOMKilled` (exit code 137).
2. **Why did pods exceed the `256Mi` memory limit?** Concurrent goroutines buffered large uncached query result sets while waiting on PostgreSQL connections.
3. **Why did hundreds of requests hit PostgreSQL simultaneously?** A cache stampede occurred when the 10-second Redis key `pulseguard:status:overview` expired under peak traffic.
4. **Why didn't HPA scale earlier?** HPA targeted CPU utilization (`70%`), whereas the workload saturated memory and DB I/O wait before CPU crossed the threshold.

## 5. What Went Well
- `PodDisruptionBudget` (`minAvailable: 1`) and `readinessProbe` prevented a total outage.
- Correlated `trace_id` links between Loki structured logs and Tempo traces narrowed root cause in under 3 minutes.
- Alertmanager delivered critical notifications to Telegram within 2 minutes of breach.

## 6. Action Items

| Priority | Action Item | Owner | Status |
| :--- | :--- | :--- | :--- |
| P0 | Add `singleflight` request coalescing around `GetStatusOverview` cache misses | Backend | Completed |
| P0 | Tune `monitor-api` memory limit to `256Mi` and keep `STATUS_CACHE_TTL` enabled | SRE | Completed |
| P1 | Add memory utilization metric (`80%`) alongside CPU (`70%`) in `monitor-api` HPA | Platform | Completed |
| P1 | Add `PulseGuardHighMemorySaturation` alert rule at 85% limit | SRE | Completed |
| P2 | Run automated `tests/load/pod-failure-drill.js` + `scripts/chaos-pod-kill.ps1` before production promotions | QA / SRE | Completed |
