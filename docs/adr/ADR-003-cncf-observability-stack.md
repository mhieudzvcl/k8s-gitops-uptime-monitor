# ADR-003: CNCF Full-Stack Observability (Prometheus, Grafana, Loki, Tempo)

- **Status:** Accepted
- **Date:** 2026-12-27
- **Deciders:** SRE / Platform Engineering

## Context
Production monitoring requires unified visibility across metrics, structured logs, distributed traces, and real-time incident alerting. Cloud-native options include AWS CloudWatch Container Insights or the open-source CNCF observability ecosystem.

## Decision
Deploy **`kube-prometheus-stack` (Prometheus, Grafana, Alertmanager)**, **Loki + Promtail**, and **Grafana Tempo + OpenTelemetry Collector**, provisioned declaratively via ArgoCD and custom dashboard JSON/PrometheusRule manifests.

## Rationale
1. **Cloud Portability (Zero Vendor Lock-In):** Runs identically across AWS EKS, budget k3s nodes, and local `k3d` clusters.
2. **Predictable Cost at Scale:** Avoids steep per-GB ingestion and custom metric fees associated with CloudWatch Container Insights.
3. **Correlated Telemetry:** Structured JSON logs include `trace_id`, enabling one-click navigation in Grafana from Loki error logs directly to Tempo distributed traces and Golden Signals panels.

## Trade-offs
- Operational responsibility for persistent storage sizing (PVC/S3) and retention policies (configured to 7 days in dev/budget tracks).
