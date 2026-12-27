# ADR-006: FinOps Hybrid Strategy (Ephemeral AWS EKS + Always-On Budget k3s)

- **Status:** Accepted
- **Date:** 2026-12-27
- **Deciders:** Cloud Architecture / FinOps

## Context
Running a Multi-AZ AWS EKS cluster with redundant NAT Gateways 24/7 costs roughly \$120-\$160/month, which is unnecessarily expensive for personal lab environments and continuous portfolio demos.

## Decision
Implement a **dual-track FinOps architecture**:
1. **Ephemeral AWS EKS (`terraform/environments/dev` & `prod`):** Uses `enable_single_nat_gateway = true` in `dev`, EC2 Spot instances for worker nodes, VPC Gateway Endpoints for S3, ECR lifecycle policies (max 10 images), Infracost PR checks, and automated teardown scripts (`scripts/teardown.ps1` / `scripts/teardown.sh`) to clean up ALB/ENIs before `terraform destroy`.
2. **Budget k3s Track (`terraform/modules/k3s-ec2` & `terraform/environments/budget-k3s`):** Single EC2 `t3.medium` with automated k3s + Cloudflare Tunnel provisioning for low-cost 24/7 live demos (~$\$5-\$15$/month).

## Rationale
- Demonstrates full enterprise AWS EKS proficiency while keeping lab costs to ~$\$1.50-\$3.00$ per session and enabling zero-cost local development via `k3d`.

## Trade-offs
- Maintaining both EKS and k3s Terraform configurations requires keeping Kubernetes manifests cloud-agnostic (handled cleanly via Helm `values.yaml` overrides).
