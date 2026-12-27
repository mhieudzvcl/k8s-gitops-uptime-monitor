# ADR-004: Remote Terraform State with S3 Encryption and DynamoDB Locking

- **Status:** Accepted
- **Date:** 2026-12-27
- **Deciders:** Infrastructure Engineering

## Context
Running Terraform with local `terraform.tfstate` files prevents collaborative workflows, breaks CI/CD automation, and risks infrastructure corruption if two executions run concurrently.

## Decision
Store Terraform state remotely in an **Amazon S3 Bucket** with Versioning, KMS Server-Side Encryption (`SSE-KMS`), and Public Access Block enabled, paired with a **DynamoDB State Lock Table** (plus Terraform `use_lockfile` readiness) provisioned via `terraform/bootstrap/`. Separate state keys per environment (`dev`, `prod`, `budget-k3s`).

## Rationale
1. **Concurrency Protection:** Prevents parallel CI or developer runs from corrupting state.
2. **State Recovery & Security:** Versioning allows rollback of state files, and KMS encryption protects sensitive resource attributes at rest.
3. **Blast Radius Isolation:** Environment-scoped state keys ensure changes in `dev` cannot impact `prod`.

## Trade-offs
- Requires running `terraform/bootstrap/` once before initializing environment workspaces.
