<#
.SYNOPSIS
    Demonstrates Argo Rollouts Canary Auto-Rollback driven by Prometheus error-rate analysis.
.DESCRIPTION
    Injects a controlled 35% HTTP 500 error rate into the monitor-api canary via CHAOS_ERROR_RATE,
    triggers a Rollout update, and watches Argo Rollouts automatically detect the breach (> 2% 5xx)
    via AnalysisTemplate and abort/rollback to the stable ReplicaSet.
#>
param(
    [string]$Namespace = "pulseguard",
    [string]$ChaosErrorRate = "0.35"
)

$ErrorActionPreference = "Stop"

Write-Host "=== [1/3] Injecting CHAOS_ERROR_RATE=$ChaosErrorRate to trigger Canary Rollout ===" -ForegroundColor Yellow
kubectl -n $Namespace patch configmap pulseguard-config --type merge -p "{`"data`":{`"CHAOS_ERROR_RATE`":`"$ChaosErrorRate`"}}"
kubectl argo rollouts restart monitor-api -n $Namespace

Write-Host "=== [2/3] Watching Argo Rollouts Canary progression & Prometheus Analysis ===" -ForegroundColor Cyan
Write-Host "TIP: Run 'k6 run -e BASE_URL=https://<your-host> tests/load/pod-failure-drill.js' in another terminal so Prometheus collects 5xx traffic." -ForegroundColor Gray
kubectl argo rollouts get rollout monitor-api -n $Namespace --watch

Write-Host "=== [3/3] Restoring CHAOS_ERROR_RATE=0.0 after demonstration ===" -ForegroundColor Green
kubectl -n $Namespace patch configmap pulseguard-config --type merge -p '{"data":{"CHAOS_ERROR_RATE":"0.0"}}'
