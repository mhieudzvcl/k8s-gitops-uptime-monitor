<#
.SYNOPSIS
    Provisions PulseGuard AWS infrastructure via Terraform and bootstraps GitOps ArgoCD.
.DESCRIPTION
    1. Runs terraform init/plan/apply for the selected environment (dev, prod, or budget-k3s).
    2. For EKS environments, updates kubeconfig and applies ArgoCD AppProject + Root App-of-Apps.
#>
param(
    [ValidateSet("dev", "prod", "budget-k3s")]
    [string]$Environment = "dev",
    [string]$AwsRegion = "ap-southeast-1",
    [switch]$InstallArgoCD
)

$ErrorActionPreference = "Stop"

Write-Host "=== [1/3] Provisioning Terraform environment: $Environment ===" -ForegroundColor Cyan
Push-Location "terraform/environments/$Environment"
try {
    terraform init -input=false
    terraform plan -out=tfplan -input=false
    terraform apply -auto-approve tfplan
    $clusterName = terraform output -raw cluster_name 2>$null
} finally {
    Pop-Location
}

if ($Environment -eq "budget-k3s") {
    Write-Host "Budget k3s EC2 instance provisioned! Connect via AWS SSM Session Manager." -ForegroundColor Green
    exit 0
}

Write-Host "=== [2/3] Configuring kubectl for EKS cluster: $clusterName ===" -ForegroundColor Cyan
aws eks update-kubeconfig --region $AwsRegion --name $clusterName
kubectl get nodes

if ($InstallArgoCD) {
    Write-Host "=== [3/3] Bootstrapping ArgoCD & App-of-Apps ===" -ForegroundColor Cyan
    helm repo add argo https://argoproj.github.io/argo-helm
    helm repo update
    helm upgrade --install argocd argo/argo-cd --namespace argocd --create-namespace --wait
    kubectl apply -f argocd/project.yaml
    kubectl apply -f argocd/root-app.yaml
    Write-Host "ArgoCD bootstrapped! Initial admin password:" -ForegroundColor Green
    $b64 = kubectl -n argocd get secret argocd-initial-admin-secret -o jsonpath="{.data.password}"
    [System.Text.Encoding]::UTF8.GetString([System.Convert]::FromBase64String($b64))
}

Write-Host "Deployment complete for environment '$Environment'." -ForegroundColor Green
