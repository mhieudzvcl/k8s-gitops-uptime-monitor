# PulseGuard — Production-Grade Uptime Monitor & Status Page (Cloud + Kubernetes + GitOps)

[![App CI & DevSecOps](https://github.com/mhieudzvcl/k8s-gitops-uptime-monitor/actions/workflows/ci.yml/badge.svg)](https://github.com/mhieudzvcl/k8s-gitops-uptime-monitor/actions/workflows/ci.yml)
[![Terraform Infrastructure CI](https://github.com/mhieudzvcl/k8s-gitops-uptime-monitor/actions/workflows/terraform.yml/badge.svg)](https://github.com/mhieudzvcl/k8s-gitops-uptime-monitor/actions/workflows/terraform.yml)

> **Cloud-Native DevOps & SRE Platform**  
> **Core Stack:** Go 1.25 Microservices • React/TypeScript Status Page • Modular Terraform (AWS VPC, EKS, ECR, Secrets Manager, k3s) • Kubernetes + Helm • GitOps (ArgoCD App-of-Apps + Argo Rollouts Canary) • DevSecOps CI/CD (GitHub Actions + AWS OIDC + Gitleaks + Trivy + SBOM + Checkov + Infracost) • Full-Stack Observability (Prometheus + Grafana + Loki + OpenTelemetry/Tempo + Alertmanager) • k6 Load & Chaos Testing.

---

## 1. Overview & Architecture

**PulseGuard** monitors HTTP/HTTPS endpoints in real time for availability, response latency, and TLS/SSL certificate expiration, presenting live availability metrics on a public **Status Page** while dispatching instant incident notifications via **Telegram / Slack**.

```mermaid
flowchart TB
    subgraph Dev["Developer & DevSecOps CI/CD"]
        GH["GitHub Repository"] -->|"PR / Push (OIDC)"| GHA["GitHub Actions CI<br/>Gitleaks • Go Test • Helm Lint • Trivy • SBOM • Checkov • Infracost"]
        GHA -->|"Push Hardened Images"| REG["GHCR / AWS ECR"]
        GHA -->|"Update Image Tag"| GITOPS["GitOps Overlays<br/>(Helm / environments)"]
    end

    subgraph Cloud["AWS VPC (Multi-AZ) / k3s Cluster"]
        subgraph Public["Public Subnets"]
            ALB["NGINX Ingress / ALB<br/>+ cert-manager TLS"]
            NAT["NAT Gateway + S3 VPC Endpoint"]
        end

        subgraph Private["Private App Subnets — Kubernetes Cluster"]
            ARGO["ArgoCD + Argo Rollouts<br/>(Canary 20% -> 50% -> 100%)"]
            FE["status-web<br/>(React + Unprivileged Nginx :8080)"]
            API["monitor-api<br/>(Go 1.25 + OTel + HPA + PDB)"]
            WORKER["probe-worker<br/>(Concurrent HTTP/TLS Prober + HPA)"]
            ESO["External Secrets Operator (IRSA)"]
        end

        subgraph Data["Private Data Subnets"]
            DB[("PostgreSQL 16")]
            REDIS[("Redis 7 Cache & Pub/Sub")]
            SM["AWS Secrets Manager (KMS)"]
        end

        subgraph Obs["CNCF Observability Stack"]
            PROM["Prometheus + ServiceMonitor"]
            LOKI["Loki (Structured JSON Logs)"]
            TEMPO["Tempo + OTel Collector"]
            GRAF["Grafana (4 Golden Signals)"]
            ALERT["Alertmanager"]
        end
    end

    GITOPS -.->|"Pull & Reconcile"| ARGO
    ARGO --> FE & API & WORKER
    ALB --> FE & API
    API --> DB & REDIS
    WORKER --> REDIS & DB
    ESO --> SM
    API & WORKER --> PROM & LOKI & TEMPO
    PROM & LOKI & TEMPO --> GRAF
    PROM --> ALERT -->|"Webhook"| NOTIFY["Telegram / Slack"]
```

---

## 2. Repository Layout

```text
k8s-gitops-uptime-monitor/
├── .github/workflows/
│   ├── ci.yml                      # Gitleaks, Go -race tests, Web build, Helm lint, Trivy, SBOM, GHCR/ECR push
│   └── terraform.yml               # terraform fmt/validate, Checkov security scan, Infracost PR comment, OIDC plan
├── services/
│   ├── monitor-api/                # Go 1.25 REST API (/api/v1/targets, /checks, /status, /incidents, /healthz, /readyz, /metrics)
│   ├── probe-worker/               # Go 1.25 concurrent HTTP + TLS expiry prober + Telegram/Slack webhook notifier
│   └── status-web/                 # React 18 + TypeScript + Vite Status Page with latency sparklines (unprivileged Nginx :8080)
├── terraform/
│   ├── bootstrap/                  # S3 KMS-encrypted state bucket + DynamoDB lock + GitHub OIDC IAM Role
│   ├── modules/                    # Reusable modules: vpc, eks, ecr, secrets (IRSA), k3s-ec2 (budget track)
│   └── environments/               # Isolated environments: dev (Spot + single NAT), prod (Multi-AZ HA), budget-k3s
├── charts/pulseguard/              # Production Helm chart (Argo Rollout, AnalysisTemplate, HPA CPU+Memory, PDB, NetworkPolicy, ESO, ServiceMonitor)
├── environments/                   # GitOps environment value overrides (dev, prod)
├── argocd/                         # AppProject, App-of-Apps root-app.yaml, cert-manager, ClusterIssuers, and child Applications
├── monitoring/
│   ├── dashboards/                 # Grafana 4 Golden Signals & Business KPIs dashboard JSON
│   ├── alerts/                     # PrometheusRule alerts, AlertmanagerConfig & Grafana Dashboard ConfigMap
│   └── values/                     # Helm values for kube-prometheus-stack, Loki, Tempo, OTel Collector
├── deploy/                         # Local Docker Compose configs (PostgreSQL init, Prometheus, OTel, Tempo, Loki, Promtail, Grafana)
├── tests/load/                     # k6 stress-test.js (HPA scale-out) & pod-failure-drill.js (zero-downtime check)
├── scripts/                        # deploy-aws.ps1, teardown.ps1/sh, canary-demo.ps1, chaos-pod-kill.ps1, local-k3d-setup.sh
├── Makefile & infracost.yml        # One-command dev/test/lint/validate/FinOps shortcuts
└── docs/
    ├── DEPLOYMENT.md               # Full deployment & verification runbook (Local, k3d, AWS EKS, Budget k3s)
    ├── API.md                      # REST API & Prometheus telemetry specification
    ├── RUNBOOK.md                  # SRE alert triage & incident response runbook
    ├── adr/                        # Architecture Decision Records (ADR-001 through ADR-006)
    ├── postmortems/                # SRE Post-mortem report (postmortem-001-oomkilled.md)
    └── 01..04-*.md                 # Architecture, Step-by-Step Guide, Config Reference, Interview Prep
```

---

## 3. Quick Start

### Option A: Local Full Stack with Docker Compose (`$0`)
Starts PostgreSQL, Redis, `monitor-api`, `probe-worker`, `status-web`, OpenTelemetry Collector, Tempo, Loki, Prometheus, and Grafana:

```bash
cp .env.example .env
docker compose up --build -d
```

- **Status Page UI:** `http://localhost:3000`
- **Monitor API:** `http://localhost:8080/api/v1/status` (`/healthz`, `/readyz`, `/metrics`)
- **Grafana Dashboards:** `http://localhost:3001` (`admin` / `pulseguard_dev_password`)
- **Prometheus:** `http://localhost:9090`

### Option B: Local Kubernetes + GitOps (`k3d` + ArgoCD + Argo Rollouts)
```bash
bash scripts/local-k3d-setup.sh
```

### Option C: AWS EKS via Terraform (Ephemeral FinOps Mode)
```bash
# 1. Bootstrap remote S3 state + DynamoDB lock + GitHub OIDC role
cd terraform/bootstrap && terraform init && terraform apply

# 2. Provision dev EKS environment (Spot instances + single NAT Gateway)
cd ../environments/dev && terraform init && terraform apply
aws eks update-kubeconfig --region ap-southeast-1 --name pulseguard-dev

# 3. Safe FinOps teardown when finished (cleans Ingress/ALBs before VPC destroy)
pwsh scripts/teardown.ps1 -Environment dev
```

---

## 4. Load Testing & Chaos Engineering Verification

Run the `k6` stress test to trigger Horizontal Pod Autoscaling (`2 -> 6` replicas):
```bash
k6 run -e BASE_URL=http://localhost:8080 tests/load/stress-test.js
```

Run the Pod Failure Chaos Drill while sustaining continuous traffic to validate `PodDisruptionBudget`, `readinessProbe`, `preStop` sleep, and Go `SIGTERM` graceful shutdown (`0%` dropped requests):
```bash
k6 run -e BASE_URL=http://localhost:8080 tests/load/pod-failure-drill.js
# In a second terminal:
pwsh scripts/chaos-pod-kill.ps1 -Namespace pulseguard -Iterations 3
```

---

## 5. Architecture Decision Records (ADRs), Deployment Runbook & SRE Artifacts

- **[Deployment & Verification Runbook (Tài liệu Triển khai Thực tế)](docs/DEPLOYMENT.md)**
- **[REST API & Prometheus Telemetry Reference](docs/API.md)**
- **[SRE Incident Response Runbook](docs/RUNBOOK.md)**
- **[Security Policy](SECURITY.md)**
- [ADR-001: Pull-Based GitOps with ArgoCD](docs/adr/ADR-001-pull-based-gitops-argocd.md)
- [ADR-002: AWS OIDC Federation for GitHub Actions](docs/adr/ADR-002-aws-oidc-github-actions.md)
- [ADR-003: CNCF Observability Stack (Prometheus, Grafana, Loki, Tempo)](docs/adr/ADR-003-cncf-observability-stack.md)
- [ADR-004: Terraform Remote State with S3 & DynamoDB Locking](docs/adr/ADR-004-terraform-remote-state-locking.md)
- [ADR-005: Progressive Canary Delivery with Argo Rollouts](docs/adr/ADR-005-canary-deployment-argo-rollouts.md)
- [ADR-006: FinOps Hybrid Strategy (Ephemeral EKS + Budget k3s)](docs/adr/ADR-006-ephemeral-eks-k3s-finops.md)
- [SRE Post-Mortem 001: OOMKilled & Cache Stampede Incident](docs/postmortems/postmortem-001-oomkilled.md)
- [Full Implementation Guide & Interview Preparation](docs/02-implementation-guide.md)
