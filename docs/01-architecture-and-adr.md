# 01 — Thiết kế Kiến trúc Chuyên sâu & Architecture Decision Records (ADR)

Tài liệu này giúp bạn hiểu rõ **vì sao hệ thống được thiết kế như vậy**. Trong phỏng vấn DevOps/Cloud, nhà tuyển dụng không chỉ hỏi *"bạn dùng công cụ gì"*, mà luôn xoáy sâu vào *"tại sao lại chọn kiến trúc này và đánh đổi (trade-off) là gì?"*.

---

## 1. Thiết kế Ứng dụng (Microservices Scope vừa đủ để làm DevOps xuất sắc)

Đừng sa đà viết nghiệp vụ app quá phức tạp mất 2 tháng. Hãy giữ app **gọn, sạch, thực tế** gồm 3 service chính:

1. **`monitor-api` (Go hoặc FastAPI/Node.js):**
   * REST API quản lý danh sách URL cần theo dõi (`POST /targets`, `GET /targets`, `GET /status`).
   * Expose endpoint bắt buộc cho K8s & Observability:
     * `GET /healthz` (Liveness probe)
     * `GET /readyz` (Readiness probe — kiểm tra kết nối DB & Redis)
     * `GET /metrics` (Prometheus metrics: `http_requests_total`, `http_request_duration_seconds`, `monitor_target_up`)
   * Xuất log dạng **JSON có cấu trúc** ra `stdout` (kèm `trace_id`, `request_id`, `level`).
2. **`probe-worker` (Go hoặc Python):**
   * Lấy danh sách target cần kiểm tra từ Redis / PostgreSQL theo chu kỳ (15s/30s/60s).
   * Thực hiện HTTP GET kiểm tra status code, response time (ms), và kiểm tra ngày hết hạn TLS/SSL certificate.
   * Ghi kết quả vào PostgreSQL và đẩy metric lên Prometheus (hoặc Pushgateway / trực tiếp `/metrics`).
   * Phát hiện trạng thái chuyển từ `UP -> DOWN` (sau 3 lần fail liên tiếp để tránh false-positive) -> bắn webhook sự cố.
3. **`status-web` (React / Vite / Next.js tĩnh build qua Nginx):**
   * Trang Status Page công khai hiển thị % Uptime (24h, 7d), biểu đồ latency, danh sách sự cố gần nhất.
   * Build thành file tĩnh serve bằng **Nginx unprivileged** (chạy cổng `8080`, non-root).

---

## 2. Thiết kế Mạng & Bảo mật (Network & Security Architecture)

### 2.1. Phân lớp mạng trên AWS VPC
* **CIDR Block:** `10.0.0.0/16` trải trên ít nhất **2 Availability Zones** (`ap-southeast-1a`, `ap-southeast-1b`) để đảm bảo High Availability (HA).
* **Public Subnets (`10.0.1.0/24`, `10.0.2.0/24`):** Chỉ đặt Application Load Balancer (Ingress) và NAT Gateway (hoặc Bastion/Cloudflare Tunnel). **Tuyệt đối không đặt Pod ứng dụng hay Database ở Public Subnet.**
* **Private App Subnets (`10.0.11.0/24`, `10.0.12.0/24`):** Đặt Worker Nodes của Kubernetes (EKS Nodes). Ra internet (kéo image, gửi alert Telegram) thông qua NAT Gateway.
* **Private Data Subnets (`10.0.21.0/24`, `10.0.22.0/24`):** Đặt RDS PostgreSQL / ElastiCache Redis. Không có route ra internet.

### 2.2. Phòng thủ nhiều lớp (Defense-in-Depth)
1. **Identity & Access:**
   * GitHub Actions dùng **OIDC Federation** để assume AWS IAM Role tạm thời (thời hạn token ~15 phút), **không tạo IAM User / Access Key tĩnh**.
   * Pod trong EKS dùng **IRSA (IAM Roles for Service Accounts)** hoặc **EKS Pod Identity** để đọc AWS Secrets Manager (quyền tối thiểu đúng 1 secret prefix).
2. **Container Hardening:**
   * Multi-stage Dockerfile -> loại bỏ compiler/build tools khỏi image cuối.
   * `securityContext`: `runAsNonRoot: true`, `readOnlyRootFilesystem: true`, `allowPrivilegeEscalation: false`, `capabilities.drop: ["ALL"]`.
3. **Cluster Network Segmentation (Kubernetes `NetworkPolicy`):**
   * Áp dụng chính sách **Default Deny All Ingress** cho namespace `pulseguard`.
   * Chỉ mở đúng các luồng hợp lệ:
     * `Ingress Controller` -> `status-web:8080` và `monitor-api:8080`
     * `monitor-api` & `probe-worker` -> `postgres:5432` và `redis:6379`
     * `Prometheus` -> `/metrics` của các pod.
4. **Secret Management:**
   * Tuyệt đối không commit file `.env` hay K8s `Secret` chứa mật khẩu thật lên Git.
   * Dùng **External Secrets Operator (ESO)** đồng bộ từ AWS Secrets Manager (hoặc **Bitnami Sealed Secrets** nếu chạy k3s budget).

---

## 3. Luồng triển khai CI/CD & GitOps (End-to-End Flow)

```mermaid
sequenceDiagram
    actor Dev as Developer
    participant AppRepo as GitHub App Repo
    participant CI as GitHub Actions (CI)
    participant ECR as AWS ECR
    participant GitOps as GitOps Repo
    participant Argo as ArgoCD / Rollouts
    participant K8s as K8s Cluster

    Dev->>AppRepo: Push PR / Merge to main
    AppRepo->>CI: Trigger CI Workflow
    CI->>CI: 1. Lint + Unit Test + Gitleaks
    CI->>CI: 2. Docker Build (Multi-stage)
    CI->>CI: 3. Trivy Scan (Fail on CRITICAL/HIGH)
    CI->>ECR: 4. Push Image (tag: git-sha) via OIDC
    CI->>GitOps: 5. Update image tag in overlays/prod
    Argo->>GitOps: 6. Detect Git Drift (Auto-sync)
    Argo->>K8s: 7. Canary Rollout (20% -> 50% -> 100%)
    Argo->>K8s: 8. Query Prometheus Error Rate
    alt Error Rate > 2%
        Argo->>K8s: Auto-Rollback to Stable Version
    else Healthy
        Argo->>K8s: Promote to 100% Traffic
    end
```

---

## 4. Architecture Decision Records (ADR)

> Hãy copy phần ADR này vào repo của bạn (thư mục `docs/adr/`). Đây là điểm cộng cực lớn cho tư duy Senior/Architect.

### ADR-001: Tách biệt App Repository và GitOps Repository (hoặc tách thư mục + Pull-based CD bằng ArgoCD)
* **Bối cảnh:** Có thể deploy lên Kubernetes trực tiếp từ GitHub Actions (`kubectl apply` / `helm upgrade` — Push-based) hoặc dùng ArgoCD (Pull-based).
* **Quyết định:** Chọn **Pull-based GitOps với ArgoCD**.
* **Lý do:**
  * Không phải mở quyền truy cập K8s API Server hoặc lưu kubeconfig admin vào GitHub Actions (giảm bề mặt tấn công).
  * Tự động phát hiện và sửa **configuration drift** (nếu ai đó lỡ sửa tay bằng `kubectl edit`, ArgoCD sẽ tự trả về trạng thái chuẩn trong Git).
  * Git trở thành **Single Source of Truth**, audit trail rõ ràng, rollback chỉ bằng `git revert`.
* **Đánh đổi:** Thêm một component cần vận hành trong cluster (tốn thêm ~300–500MB RAM).

### ADR-002: Sử dụng AWS OIDC thay vì Static IAM Access Keys cho GitHub Actions
* **Bối cảnh:** CI cần quyền push image lên ECR và chạy Terraform plan/apply.
* **Quyết định:** Cấu hình GitHub OIDC Identity Provider trên AWS IAM, giới hạn điều kiện `sub` đúng repo và nhánh `main`.
* **Lý do:** Loại bỏ hoàn toàn rủi ro rò rỉ Access Key dài hạn, không cần quy trình xoay vòng key thủ công.

### ADR-003: Chọn `kube-prometheus-stack` + `Loki` thay vì dùng hoàn toàn AWS CloudWatch
* **Bối cảnh:** Cần theo dõi metrics, logs và cảnh báo cho cụm Kubernetes.
* **Quyết định:** Triển khai bộ công cụ mã nguồn mở chuẩn CNCF (Prometheus + Grafana + Loki + Alertmanager).
* **Lý do:**
  * Tránh bị khóa công nghệ (vendor lock-in), chạy giống hệt nhau trên EKS, GKE hay k3s on-premise.
  * Chi phí thấp hơn đáng kể so với CloudWatch Container Insights khi log/metrics tăng.
  * Là kỹ năng bắt buộc trong phần lớn JD DevOps/SRE.
* **Đánh đổi:** Tự chịu trách nhiệm quản lý dung lượng lưu trữ (PVC/S3) và cấu hình retention.

### ADR-004: Chọn Terraform Remote State trên S3 + State Locking
* **Bối cảnh:** Nếu chạy Terraform với file `terraform.tfstate` local, không thể chạy từ CI/CD và dễ hỏng hạ tầng khi nhiều người chạy song song.
* **Quyết định:** Lưu state trên S3 Bucket (bật Versioning + SSE-KMS Encryption + Block Public Access) kèm State Lock (S3 native lock từ Terraform 1.10+ hoặc DynamoDB table).
* **Đánh đổi:** Cần một bước bootstrap tạo bucket state trước tiên.

### ADR-005: Canary Deployment bằng Argo Rollouts kết hợp Prometheus Analysis
* **Bối cảnh:** Rolling Update mặc định của Kubernetes chỉ kiểm tra Readiness Probe, không kiểm tra tỷ lệ lỗi HTTP 5xx hay độ trễ tăng vọt sau khi deploy.
* **Quyết định:** Dùng Argo Rollouts chia lưu lượng 20% -> phân tích metric từ Prometheus trong 2 phút -> 50% -> 100%. Nếu error rate > 2%, tự động abort và rollback.
* **Đánh đổi:** Cần Ingress Controller hỗ trợ chia traffic theo trọng số (NGINX Ingress hoặc AWS Load Balancer Controller).

### ADR-006: Quản lý chi phí với Ephemeral EKS / k3s Hybrid Strategy
* **Bối cảnh:** Chạy EKS + Multi-AZ NAT Gateway 24/7 tốn khoảng \$120–\$160/tháng — quá cao cho dự án cá nhân.
* **Quyết định:** Dùng biến Terraform `enable_single_nat_gateway = true` cho môi trường `dev`, sử dụng Spot Instances cho worker nodes, cung cấp script `destroy` cuối ngày, đồng thời hỗ trợ manifest tương thích k3s để duy trì bản live demo 24/7 chi phí thấp.

---

## 5. Chỉ số Giám sát chuẩn SRE (4 Golden Signals)

Bạn cần thiết kế Grafana Dashboard cho `PulseGuard` bám sát 4 chỉ số cốt lõi:

| Golden Signal | Metric Prometheus cụ thể | Ngưỡng cảnh báo (Alert Rule) |
| :--- | :--- | :--- |
| **Latency** | `histogram_quantile(0.95, sum(rate(http_request_duration_seconds_bucket[5m])) by (le))` | P95 > `500ms` trong 5 phút (Warning) |
| **Traffic** | `sum(rate(http_requests_total[1m])) by (service)` | Drop đột ngột > 80% so với baseline |
| **Errors** | `sum(rate(http_requests_total{status=~"5.."}[5m])) / sum(rate(http_requests_total[5m]))` | Error rate > `2%` trong 3 phút (Critical -> Telegram) |
| **Saturation** | CPU/Memory usage so với Pod Limits (`container_cpu_usage_seconds_total`, `container_memory_working_set_bytes`) | > `85%` trong 5 phút + Pod Restart > 3 lần/10 phút |
