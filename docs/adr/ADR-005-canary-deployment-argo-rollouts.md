# ADR-005: Progressive Canary Delivery with Argo Rollouts and Prometheus Analysis

- **Status:** Accepted
- **Date:** 2026-12-27
- **Deciders:** SRE / Release Engineering

## Context
Standard Kubernetes `Deployment` rolling updates rely solely on Pod `readinessProbe` checks. A release can pass readiness checks yet introduce subtle HTTP 5xx regressions or latency spikes under real production traffic.

## Decision
Manage `monitor-api` workloads with an **Argo Rollouts `Rollout`** resource using a Canary traffic progression (`20% -> 50% -> 100%`) gated by a Prometheus `AnalysisTemplate` that validates HTTP non-5xx success rate `>= 98%`.

## Rationale
1. **Controlled Blast Radius:** Exposes only 20% of live traffic to a new release during initial verification.
2. **Automated Metric-Driven Rollback:** If 5xx error rates exceed 2% over the analysis window, Argo Rollouts automatically aborts the rollout and shifts 100% of traffic back to the stable ReplicaSet without manual intervention.

## Trade-offs
- Requires an Ingress Controller supporting weighted traffic splitting (NGINX Ingress Controller or AWS Load Balancer Controller) and the Argo Rollouts controller installed in the cluster.
