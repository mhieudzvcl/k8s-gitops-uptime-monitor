# PulseGuard — Production-Grade Uptime Monitor & Status Page (Cloud + Kubernetes + GitOps)

> **Dự án 01 trong bộ Portfolio Cloud & DevOps**  
> **Trọng tâm:** Infrastructure as Code (Terraform), Kubernetes (EKS hoặc k3s), GitOps (ArgoCD + Argo Rollouts), DevSecOps CI/CD (GitHub Actions + OIDC), Full-stack Observability (Prometheus + Grafana + Loki + OpenTelemetry) và Load Testing (k6).

---

## 1. Mục tiêu & Giá trị thực tế của dự án

**Vấn đề giải quyết:** Các team kỹ thuật cần một hệ thống theo dõi tình trạng sống/chết (uptime), độ trễ (latency), hạn chứng chỉ SSL của các website/API theo thời gian thực, hiển thị công khai qua **Status Page** và gửi cảnh báo tức thì qua **Telegram / Slack** khi dịch vụ gặp sự cố.

**Vì sao nhà tuyển dụng đánh giá cực cao dự án này?**
1. **Ứng dụng mang tính "meta" với nghề DevOps/SRE:** Thay vì làm web thương mại điện tử đại trà, bạn xây dựng chính một công cụ giám sát hạ tầng.
2. **Đủ độ phức tạp của hệ thống Microservices thực tế:** Có API, Worker chạy định kỳ (cron/queue), Database, Cache, Frontend — đủ để chứng minh khả năng thiết kế mạng, autoscaling, quản lý secret và zero-downtime deployment.
3. **100% tự động hóa (Zero ClickOps):** Toàn bộ hạ tầng AWS dựng và hủy bằng Terraform; mọi thay đổi ứng dụng đi qua CI/CD có quét bảo mật và triển khai bằng GitOps.

---

## 2. Kiến trúc tổng quan (High-Level Architecture)

```mermaid
flowchart TB
    subgraph Dev["Developer Workflow"]
        GH["GitHub App Repo"] -->|"PR / Push (OIDC)"| GHA["GitHub Actions CI<br/>Lint • Test • Trivy • Checkov • Infracost"]
        GHA -->|"Push Signed Image"| ECR["Container Registry<br/>(AWS ECR / GHCR)"]
        GHA -->|"Update Image Tag"| GITOPS["GitHub GitOps Repo<br/>(Helm / Kustomize)"]
    end

    subgraph Cloud["AWS VPC (Multi-AZ) / k3s Cluster"]
        subgraph Public["Public Subnets"]
            ALB["Ingress / ALB<br/>+ TLS (cert-manager)"]
            NAT["NAT Gateway / VPC Endpoints"]
        end

        subgraph Private["Private Subnets — Kubernetes Cluster"]
            ARGO["ArgoCD + Argo Rollouts<br/>(GitOps Controller)"]
            FE["Status Page UI<br/>(React / Next.js)"]
            API["Monitor API Service<br/>(Go / Node.js + HPA)"]
            WORKER["Probe Worker Pool<br/>(HTTP / SSL Checker + HPA)"]
            ESO["External Secrets Operator"]
        end

        subgraph Data["Data Layer"]
            DB[("PostgreSQL<br/>(RDS / CloudNativePG)")]
            REDIS[("Redis<br/>(Job Queue & Cache)")]
            SM["AWS Secrets Manager"]
        end

        subgraph Obs["Observability Stack"]
            PROM["Prometheus"]
            LOKI["Loki + Promtail"]
            TEMPO["Tempo (OTel Traces)"]
            GRAF["Grafana Dashboards"]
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
    PROM --> ALERT -->|"Webhook"| NOTIFY["Slack / Telegram"]
```

---

## 3. Tech Stack chi tiết

| Lớp (Layer) | Công nghệ chính (Production Track - AWS) | Phương án tiết kiệm chi phí (Budget Track) |
| :--- | :--- | :--- |
| **Application** | Go (hoặc Node.js/FastAPI) + React/Next.js + PostgreSQL + Redis | Giữ nguyên |
| **Containerization** | Multi-stage Docker, Distroless/Alpine, non-root user | Giữ nguyên |
| **IaC** | Terraform (Modules, S3 + DynamoDB State Lock) | Terraform quản lý VPS (EC2 t3.medium / Hetzner) + Cloudflare |
| **Orchestration** | AWS EKS (Managed Node Groups / Karpenter) | **k3s** trên 1–2 EC2 Spot hoặc VPS (chỉ ~\$5–\$10/tháng) |
| **CI Pipeline** | GitHub Actions + AWS OIDC (không dùng Access Key tĩnh) | GitHub Actions + GHCR (miễn phí cho repo public) |
| **Security (DevSecOps)** | Gitleaks, Trivy, Checkov, External Secrets Operator, NetworkPolicy | Gitleaks, Trivy, Checkov, Sealed Secrets, NetworkPolicy |
| **CD & Progressive Delivery** | ArgoCD + Helm/Kustomize + Argo Rollouts (Canary) | Giữ nguyên |
| **Observability** | kube-prometheus-stack, Loki, OpenTelemetry + Tempo, Alertmanager | Giữ nguyên (giảm retention xuống 3–7 ngày) |
| **Load & Chaos Testing** | k6 + Pod failure / Latency injection drill | Giữ nguyên |
| **FinOps** | Infracost (comment trên PR) + Teardown script | Infracost + tự động tắt EC2 ban đêm |

---

## 4. Cấu trúc tài liệu trong thư mục này

Hãy đọc và triển khai lần lượt theo thứ tự sau:

1. [`docs/01-architecture-and-adr.md`](./docs/01-architecture-and-adr.md) — Thiết kế kiến trúc mạng, bảo mật, luồng dữ liệu và **Architecture Decision Records (ADR)** giải thích lý do chọn công nghệ.
2. [`docs/02-implementation-guide.md`](./docs/02-implementation-guide.md) — Hướng dẫn triển khai từng bước từ Phase 0 đến Phase 7 (kèm lệnh kiểm tra ở mỗi bước và kịch bản Load Test + Post-mortem).
3. [`docs/03-repo-templates-and-configs.md`](./docs/03-repo-templates-and-configs.md) — Bộ cấu trúc thư mục repo chuẩn và các file cấu hình mẫu sẵn sàng copy (`Dockerfile`, CI workflow, Terraform, Helm, ArgoCD, k6, Alert rules).
4. [`docs/04-cv-and-interview-prep.md`](./docs/04-cv-and-interview-prep.md) — Mẫu viết CV (tiếng Việt + tiếng Anh), kịch bản quay video demo 3 phút và bộ câu hỏi phỏng vấn chuyên sâu.

---

## 5. Dự toán chi phí Cloud & Chiến lược tối ưu (FinOps)

> [!IMPORTANT]
> **Nguyên tắc vàng khi làm portfolio Cloud:** Không bao giờ để AWS EKS + NAT Gateway chạy 24/7 cả tháng nếu không cần thiết.

| Chế độ triển khai | Thành phần chính | Chi phí ước tính | Khuyến nghị sử dụng |
| :--- | :--- | :--- | :--- |
| **Ephemeral AWS EKS** (Bật khi dev/demo, tắt sau khi xong) | 1 EKS Control Plane ($\$0.10$/h) + 2x `t3.medium` Spot + 1 NAT Gateway | **~$\$1.50 - \$3.00$ / buổi lab 6 giờ** (nếu `terraform destroy` cuối ngày) | Dùng khi luyện EKS chuẩn doanh nghiệp, quay video demo và chụp ảnh kiến trúc |
| **Budget k3s Always-On** | 1 EC2 `t3.medium` (hoặc VPS 4GB RAM) + Cloudflare Tunnel (không tốn ALB/NAT) | **~$\$5 - \$15$ / tháng** (hoặc Free Tier credit) | Dùng để chạy live 24/7 gắn link demo trực tiếp lên CV |
| **Local Dev (Kind / k3d)** | Docker Desktop / WSL2 + `k3d` | **$\$0$** | Dùng trong giai đoạn viết code app, Helm chart, ArgoCD, Prometheus |

---

## 6. Định nghĩa "Hoàn thành" (Definition of Done)

Dự án chỉ thực sự sẵn sàng đưa vào CV khi bạn có đủ:
- [ ] 2 repo sạch đẹp trên GitHub (`pulseguard-app` và `pulseguard-gitops`, hoặc monorepo tách thư mục rõ ràng).
- [ ] 100% hạ tầng dựng lên và hủy sạch chỉ bằng lệnh Terraform (không cấu hình tay trên Console).
- [ ] Pull Request có tự động chạy: Unit test, Trivy scan, Checkov scan, Gitleaks và **Infracost** comment chi phí.
- [ ] ArgoCD hiển thị trạng thái `Synced` & `Healthy`, có minh chứng **Canary rollout + tự động Rollback** khi lỗi.
- [ ] Dashboard Grafana hiển thị đủ **4 Golden Signals** (Latency, Traffic, Errors, Saturation) + ảnh chụp cảnh báo bắn về Telegram/Slack.
- [ ] Kết quả chạy **k6 Load Test** chứng minh HPA tự động scale pod từ 2 lên 5 không rớt request (`0% error rate`).
- [ ] 1 file **Post-mortem mẫu** mô phỏng sự cố thực tế và 1 **video demo 2–3 phút** nhúng trong `README.md`.
