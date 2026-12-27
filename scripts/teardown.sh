#!/usr/bin/env bash
set -euo pipefail

ENVIRONMENT="${1:-dev}"
AWS_REGION="${2:-ap-southeast-1}"

echo "=== [1/3] Cleaning up Kubernetes Ingress & LoadBalancer resources ==="
if command -v kubectl >/dev/null 2>&1; then
  kubectl delete ingress --all -A --ignore-not-found=true || true
  kubectl delete svc -A --field-selector spec.type=LoadBalancer --ignore-not-found=true || true
  echo "Waiting 30 seconds for AWS to release ALBs and ENIs..."
  sleep 30
fi

echo "=== [2/3] Running terraform destroy for environment: ${ENVIRONMENT} ==="
(
  cd "terraform/environments/${ENVIRONMENT}"
  terraform init -input=false
  terraform destroy -auto-approve -input=false
)

echo "=== [3/3] Checking for orphaned AWS resources in ${AWS_REGION} ==="
if command -v aws >/dev/null 2>&1; then
  echo "Unattached EBS Volumes:"
  aws ec2 describe-volumes --region "${AWS_REGION}" \
    --filters Name=status,Values=available \
    --query "Volumes[*].{ID:VolumeId,SizeGB:Size,State:State}" --output table

  echo "Unassociated Elastic IPs:"
  aws ec2 describe-addresses --region "${AWS_REGION}" \
    --query "Addresses[?AssociationId==null].{AllocationId:AllocationId,PublicIp:PublicIp}" --output table

  echo "Active NAT Gateways:"
  aws ec2 describe-nat-gateways --region "${AWS_REGION}" \
    --filter Name=state,Values=available \
    --query "NatGateways[*].{ID:NatGatewayId,State:State,VpcId:VpcId}" --output table
fi

echo "Teardown completed cleanly."
