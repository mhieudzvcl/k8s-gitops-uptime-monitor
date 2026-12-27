# ADR-001: Pull-Based GitOps Delivery with ArgoCD

- **Status:** Accepted
- **Date:** 2026-12-27
- **Deciders:** Platform / DevOps Engineering

## Context
Deploying Kubernetes manifests from CI pipelines can follow either a **push-based** model (`kubectl apply` / `helm upgrade` directly from GitHub Actions) or a **pull-based GitOps** model where an in-cluster controller reconciles cluster state continuously from Git.

## Decision
Adopt **pull-based GitOps using ArgoCD** with the **App-of-Apps** pattern (`argocd/root-app.yaml`), keeping Kubernetes packaging (`charts/`, `environments/`, `argocd/`) cleanly separated from application source code (`services/`).

## Rationale
1. **Reduced Attack Surface:** CI pipelines never require cluster-admin `kubeconfig` credentials or inbound network access to the private EKS Kubernetes API server.
2. **Continuous Drift Detection & Self-Healing:** Manual changes (`kubectl edit`) are automatically detected and reconciled back to the declarative state in Git.
3. **Immutable Audit Trail & Fast Rollback:** Every production change maps to a signed/reviewed Git commit, enabling instant rollback via `git revert`.

## Trade-offs
- Adds an in-cluster control-plane component (~300-500 MB RAM overhead) that requires RBAC governance (`AppProject`) and lifecycle maintenance.
