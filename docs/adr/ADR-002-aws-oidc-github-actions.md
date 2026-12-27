# ADR-002: AWS OIDC Federation for GitHub Actions CI/CD

- **Status:** Accepted
- **Date:** 2026-12-27
- **Deciders:** Security / DevOps Engineering

## Context
GitHub Actions workflows require AWS permissions to push container images to Amazon ECR and execute Terraform plan/apply operations. Traditional setups store long-lived IAM User static keys (`AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY`) in GitHub Secrets.

## Decision
Use **GitHub OIDC Identity Federation** with AWS IAM (`token.actions.githubusercontent.com`), scoping the IAM Role trust policy `sub` claim strictly to `repo:mhieudzvcl/k8s-gitops-uptime-monitor:*`.

## Rationale
1. **Zero Static Credentials:** Eliminates long-lived IAM access keys that can leak or require manual rotation schedules.
2. **Short-Lived Scoped Tokens:** AWS STS issues ephemeral credentials valid only for the workflow execution window (~15 minutes).
3. **Least-Privilege Separation:** Distinct trust conditions allow read-only `terraform plan` on Pull Requests while restricting `terraform apply` and ECR pushes to protected `main` / approved environments.

## Trade-offs
- Requires an initial bootstrap phase (`terraform/bootstrap/`) to create the AWS IAM OIDC Provider and trust role before CI pipelines execute.
