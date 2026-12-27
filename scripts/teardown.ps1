<#
.SYNOPSIS
    Safely tears down PulseGuard ephemeral AWS EKS infrastructure to prevent lingering cloud charges.
.DESCRIPTION
    1. Deletes Kubernetes Ingress and LoadBalancer Services so AWS releases ALBs and ENIs before VPC teardown.
    2. Runs `terraform destroy -auto-approve` for the selected environment.
    3. Audits AWS for any orphaned NAT Gateways, Elastic IPs, or unattached EBS volumes.
#>
param(
    [ValidateSet("dev", "prod", "budget-k3s")]
    [string]$Environment = "dev",
    [string]$AwsRegion = "ap-southeast-1"
)

$ErrorActionPreference = "Stop"

Write-Host "=== [1/3] Cleaning up Kubernetes Ingress & LoadBalancer resources ===" -ForegroundColor Cyan
if (Get-Command kubectl -ErrorAction SilentlyContinue) {
    kubectl delete ingress --all -A --ignore-not-found=true 2>$null
    kubectl delete svc -A --field-selector spec.type=LoadBalancer --ignore-not-found=true 2>$null
    Write-Host "Waiting 30 seconds for AWS to deprovision Load Balancers and ENIs..."
    Start-Sleep -Seconds 30
} else {
    Write-Warning "kubectl not found; skipping Kubernetes ingress cleanup."
}

Write-Host "=== [2/3] Destroying Terraform environment: $Environment ===" -ForegroundColor Cyan
Push-Location "terraform/environments/$Environment"
try {
    terraform init -input=false
    terraform destroy -auto-approve -input=false
} finally {
    Pop-Location
}

Write-Host "=== [3/3] Auditing for orphaned AWS FinOps cost items in $AwsRegion ===" -ForegroundColor Cyan
if (Get-Command aws -ErrorAction SilentlyContinue) {
    Write-Host "Unattached EBS volumes:"
    aws ec2 describe-volumes --region $AwsRegion --filters Name=status,Values=available --query "Volumes[*].{ID:VolumeId,SizeGB:Size,State:State}" --output table

    Write-Host "Unassociated Elastic IPs:"
    aws ec2 describe-addresses --region $AwsRegion --query "Addresses[?AssociationId==null].{AllocationId:AllocationId,PublicIp:PublicIp}" --output table

    Write-Host "Active NAT Gateways:"
    aws ec2 describe-nat-gateways --region $AwsRegion --filter Name=state,Values=available --query "NatGateways[*].{ID:NatGatewayId,State:State,VpcId:VpcId}" --output table
}

Write-Host "Teardown complete for environment '$Environment'." -ForegroundColor Green
