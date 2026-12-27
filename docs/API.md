# PulseGuard REST API & Telemetry Reference

Base URL (local Docker Compose): `http://localhost:8080`  
Base URL (Kubernetes Ingress): `https://<your-domain>`

All JSON API responses include:
- `X-Request-ID`: Correlated request identifier (propagated into structured JSON logs and OpenTelemetry spans).
- `X-Cache`: Cache status on `GET /api/v1/status` (`HIT`, `MISS`, or `COALESCED` via `singleflight`).

---

## 1. Kubernetes Probe & Observability Endpoints

### `GET /healthz`
Lightweight liveness probe (process health only — intentionally decoupled from PostgreSQL/Redis to prevent cascading pod restarts).
- **Response `200 OK`:**
```json
{
  "service": "monitor-api",
  "status": "ok"
}
```

### `GET /readyz`
Readiness probe validating active connectivity to PostgreSQL and Redis.
- **Response `200 OK` (Ready):**
```json
{
  "status": "ready",
  "checks": {
    "postgres": "ok",
    "redis": "ok"
  }
}
```
- **Response `503 Service Unavailable`:** Returned when PostgreSQL or Redis is unreachable so Kubernetes removes the pod from Service endpoints.

### `GET /metrics`
Prometheus text exposition format:
- **monitor-api (`:8080/metrics`):**
  - `http_requests_total{service, method, path, status}`
  - `http_request_duration_seconds_bucket{service, method, path, le}`
  - `monitor_target_up{name, url}`
  - `pulseguard_active_targets_total`
- **probe-worker (`:8081/metrics`):**
  - `pulseguard_target_up{name, url}`
  - `pulseguard_target_latency_ms{name, url}`
  - `pulseguard_target_ssl_expiry_days{name, url}`
  - `pulseguard_probe_runs_total{status}`

---

## 2. Target Management Endpoints

### `GET /api/v1/targets`
Lists all registered targets with computed 24-hour and 7-day uptime percentages, latest latency, HTTP status code, and TLS certificate days remaining.

```bash
curl -s http://localhost:8080/api/v1/targets | jq .
```

### `POST /api/v1/targets`
Registers a new HTTP/HTTPS endpoint for periodic probing and notifies `probe-worker` via Redis Pub/Sub (`pulseguard:targets:updated`) for immediate probing.

- **Request Body:**
```json
{
  "name": "GitHub API",
  "url": "https://api.github.com",
  "interval_seconds": 30,
  "timeout_seconds": 10
}
```
- **Validation Rules:**
  - `name`: Required, max 120 characters.
  - `url`: Required, valid `http://` or `https://` URL, unique.
  - `interval_seconds`: `10` to `3600` (defaults to `30`).
  - `timeout_seconds`: `1` to `60` (defaults to `10`).
- **Responses:** `201 Created`, `400 Bad Request`, `409 Conflict` (duplicate URL).

### `DELETE /api/v1/targets/{id}`
Deletes a monitored target and cascades deletion to its `check_results` and `incidents`.
- **Responses:** `204 No Content`, `400 Bad Request`, `404 Not Found`.

### `GET /api/v1/targets/{id}/checks?limit=30`
Returns chronological latency and status history points (up to `120`) for rendering latency sparklines on `status-web`.

```json
{
  "target_id": 1,
  "count": 2,
  "checks": [
    {
      "checked_at": "2026-12-27T11:30:00Z",
      "latency_ms": 42.15,
      "status": "UP"
    }
  ]
}
```

---

## 3. Status Page & Incident Endpoints

### `GET /api/v1/status`
Aggregated Status Page payload cached in Redis (`STATUS_CACHE_TTL`, default `10s`) and protected against cache stampedes via Go `singleflight`.

```json
{
  "overall_status": "OPERATIONAL",
  "total_targets": 3,
  "up_targets": 3,
  "down_targets": 0,
  "avg_latency_ms": 48.2,
  "uptime_24h": 100.0,
  "uptime_7d": 99.98,
  "targets": [],
  "recent_incidents": [],
  "generated_at": "2026-12-27T11:40:00Z"
}
```

### `GET /api/v1/incidents?limit=20`
Lists the most recent `OPEN` and `RESOLVED` downtime incidents triggered after `FAILURE_THRESHOLD` (default `3`) consecutive probe failures.
