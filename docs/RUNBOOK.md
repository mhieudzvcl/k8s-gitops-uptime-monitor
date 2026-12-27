# PulseGuard SRE Incident Response Runbook

This runbook maps every Prometheus alert in `monitoring/alerts/pulseguard-rules.yaml` to fast, deterministic triage and remediation commands.

---

## 1. `MonitorApiHighErrorRate` (Critical — 5xx > 2% for 3m)
1. **Check recent rollout / ArgoCD sync first (stop the bleeding):**
   ```bash
   kubectl argo rollouts get rollout monitor-api -n pulseguard
   # If a Canary is degraded and has not yet aborted:
   kubectl argo rollouts abort monitor-api -n pulseguard
   ```
2. **Correlate Logs -> Traces in Grafana:**
   - Open Grafana Explore -> **Loki**: `{namespace="pulseguard", app="monitor-api"} | json | status >= 500`
   - Click the `TraceID` derived field to jump directly into **Tempo** and inspect slow or failing DB/Redis spans.
3. **Verify ConfigMap chaos flag:**
   ```bash
   kubectl get configmap pulseguard-config -n pulseguard -o jsonpath='{.data.CHAOS_ERROR_RATE}'
   ```

---

## 2. `MonitorApiHighLatencyP95` (Warning — P95 > 500ms for 5m)
1. **Inspect HPA scaling and pod CPU/Memory saturation:**
   ```bash
   kubectl get hpa -n pulseguard
   kubectl top pods -n pulseguard
   ```
2. **Check Redis cache hit behavior:**
   ```bash
   curl -i https://<your-domain>/api/v1/status | grep -i x-cache
   ```
   If `X-Cache` stays `MISS`, verify Redis readiness (`kubectl get pods -n pulseguard -l app=redis`).
3. **Check PostgreSQL connection pressure** and confirm `singleflight` coalescing is active on `GET /api/v1/status`.

---

## 3. `PulseGuardPodCrashLooping` (Critical — > 3 restarts in 10m)
1. **Identify termination reason & exit code:**
   ```bash
   kubectl describe pod <pod-name> -n pulseguard
   kubectl logs <pod-name> -n pulseguard --previous
   ```
   - **Exit Code `137` (`OOMKilled`):** Inspect memory usage trend in Grafana and adjust `resources.limits.memory` in `environments/<env>/values.yaml` via Git PR.
   - **Exit Code `1`:** Inspect JSON error logs (commonly missing `ExternalSecret` sync or invalid `DATABASE_URL`).
2. **Verify External Secrets sync status:**
   ```bash
   kubectl get externalsecret,secretstore -n pulseguard
   kubectl describe externalsecret pulseguard-app-secrets -n pulseguard
   ```

---

## 4. `PulseGuardHighMemorySaturation` (Warning — > 85% limit for 5m)
1. Verify HPA is scaling horizontally on memory (`targetMemoryUtilizationPercentage: 80`).
2. Check for abnormal traffic spikes in Grafana (`Traffic — Request Rate (RPS)`) or uncached query bursts.
3. Reference [Post-Mortem 001](postmortems/postmortem-001-oomkilled.md) for historical OOMKilled remediation.

---

## 5. `MonitoredTargetDown` (Critical — `pulseguard_target_up == 0` for 2m)
1. Check `probe-worker` logs for exact failure cause (DNS, timeout, TLS handshake, HTTP 5xx):
   ```bash
   kubectl logs -n pulseguard -l app=probe-worker --tail=100
   ```
2. Verify outbound NAT Gateway / DNS egress from worker pods if multiple unrelated targets report `DOWN` simultaneously.

---

## 6. `MonitoredTargetSSLExpiringSoon` (Warning — `< 14` days remaining)
1. Identify the target URL from the alert annotation and notify the service owner to renew TLS certificates.
2. If the certificate belongs to PulseGuard's own Ingress, verify `cert-manager` status:
   ```bash
   kubectl get certificate,certificaterequest,order -n pulseguard
   kubectl describe certificate pulseguard-prod-tls -n pulseguard
   ```

---

## 7. ArgoCD Drift & Recovery
```bash
# Inspect out-of-sync resources
kubectl get applications -n argocd

# Force hard refresh from Git main branch
kubectl -n argocd patch application pulseguard-prod --type merge -p '{"metadata":{"annotations":{"argocd.argoproj.io/refresh":"hard"}}}'
```
