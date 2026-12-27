<#
.SYNOPSIS
    Chaos Engineering Pod Termination Drill for PulseGuard monitor-api.
.DESCRIPTION
    Randomly deletes a running monitor-api pod while k6 continuous load testing is active,
    validating PDB (minAvailable: 1), readinessProbe, preStop hook, and graceful shutdown.
#>
param(
    [string]$Namespace = "pulseguard",
    [int]$Iterations = 3,
    [int]$DelaySeconds = 30
)

$ErrorActionPreference = "Stop"

for ($i = 1; $i -le $Iterations; $i++) {
    $pod = kubectl get pods -n $Namespace -l app=monitor-api -o jsonpath="{.items[0].metadata.name}"
    if (-not $pod) {
        throw "No running monitor-api pods found in namespace $Namespace"
    }

    Write-Host "[$i/$Iterations] Terminating pod '$pod' in namespace '$Namespace'..." -ForegroundColor Yellow
    kubectl delete pod $pod -n $Namespace --grace-period=30
    Write-Host "Waiting ${DelaySeconds}s to observe HPA/Rollout recovery..."
    Start-Sleep -Seconds $DelaySeconds
    kubectl get pods -n $Namespace -l app=monitor-api
}

Write-Host "Chaos drill completed. Verify k6 reported 0.00% dropped requests." -ForegroundColor Green
