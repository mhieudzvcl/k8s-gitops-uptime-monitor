# 02 — Hướng dẫn Triển khai Chi tiết Từng Bước (Step-by-Step Implementation Guide)

Lộ trình chia làm **8 Phase (Phase 0 -> Phase 7)**. Bạn có thể hoàn thành trong khoảng **2–4 tuần** (mỗi ngày 2–3 giờ). Mỗi Phase đều có **Tiêu chí nghiệm thu (Verification)** để đảm bảo làm tới đâu chắc tới đó.

---

## Phase 0: Chuẩn bị Môi trường & Công cụ (Ngày 1)

### 0.1. Cài đặt công cụ trên máy local
Đảm bảo máy bạn đã có:
* `git`, `docker` (Docker Desktop / WSL2)
* `terraform` (>= 1.9)
* `kubectl`, `helm`, `kustomize`
* `aws` CLI v2 (đã cấu hình profile riêng, **không dùng Root account**!)
* `k3d` hoặc `kind` (để test K8s miễn phí trên local trước khi đẩy lên AWS)
* `trivy`, `checkov`, `gitleaks`, `k6`

### 0.2. Thiết lập AWS Account an toàn (Bắt buộc trước khi tạo tài nguyên)
1. Bật **MFA** cho Root Account và tạo một IAM Admin User/SSO riêng cho việc học.
2. Vào **AWS Billing -> Budgets** tạo ngay **Zero-Spend / \$10 Monthly Budget** gửi email cảnh báo khi chi phí đạt 50%, 80%, 100%.
3. Khởi tạo **Terraform Remote State Bootstrap** (tạo 1 S3 bucket tên `pulseguard-tfstate-<your-id>` bật Versioning + Encryption, và 1 DynamoDB table `pulseguard-tflock` với partition key `LockID` dạng String).
4. Tạo **GitHub OIDC Provider** trên AWS IAM (`https://token.actions.githubusercontent.com`, audience `sts.amazonaws.com`) và 1 IAM Role tên `github-actions-pulseguard-role` có Trust Policy chỉ cho phép repo của bạn assume.

### 0.3. Khởi tạo 2 GitHub Repositories (hoặc 1 Monorepo)
Khuyên dùng **2 Repo tách biệt** (chuẩn GitOps doanh nghiệp):
* `pulseguard-app`: Chứa mã nguồn ứng dụng, `Dockerfile`, unit tests, `k6/` load tests và CI workflow.
* `pulseguard-infra-gitops`: Chứa `terraform/` (hạ tầng AWS), `charts/` (Helm chart), `environments/` (`dev`, `prod`), `argocd/` và `monitoring/`.

**Nghiệm thu Phase 0:**
- Chạy `aws sts get-caller-identity` ra đúng IAM user/role.
- Có sẵn S3 State Bucket + Billing Alert đã kích hoạt.

---

## Phase 1: Xây dựng Ứng dụng & Container Hardening (Ngày 2–4)

### 1.1. Viết 3 thành phần ứng dụng tối giản nhưng chuẩn Production
1. **`monitor-api` (Go / Gin hoặc FastAPI):**
   * Endpoints: `POST /api/v1/targets`, `GET /api/v1/targets`, `GET /api/v1/status`, `GET /healthz`, `GET /readyz`, `GET /metrics`.
   * Expose Prometheus metrics bằng thư viện chính thức (`prometheus/client_golang` hoặc `prometheus-fastapi-instrumentator`).
   * Tích hợp **OpenTelemetry SDK** để gửi trace (HTTP request -> DB query) qua OTLP gRPC/HTTP.
   * Ghi log dạng JSON (`slog` trong Go hoặc `structlog` trong Python).
   * Xử lý **Graceful Shutdown** khi nhận tín hiệu `SIGTERM` từ Kubernetes (chờ xử lý nốt request đang chạy trước khi tắt).
2. **`probe-worker`:**
   * Mỗi 30 giây đọc danh sách URL từ DB/Redis, gọi HTTP check song song (goroutines / asyncio), đo response time và hạn SSL certificate.
   * Lưu bản ghi check vào PostgreSQL; nếu URL lỗi 3 lần liên tiếp thì gọi Webhook gửi cảnh báo về Telegram/Slack.
   * Expose `/metrics` gồm gauge `pulseguard_target_up{url="..."}` và `pulseguard_target_latency_ms{url="..."}`.
3. **`status-web`:**
   * Giao diện sạch gọn hiển thị danh sách dịch vụ đang theo dõi (Xanh = Operational, Đỏ = Down), biểu đồ latency và % Uptime.

### 1.2. Đóng gói Docker chuẩn Bảo mật
* Viết **Multi-stage Dockerfile** (stage 1: build binary/assets; stage 2: copy vào `gcr.io/distroless/static-debian12:nonroot` hoặc `alpine` đã tạo user `appuser`).
* Tạo `.dockerignore` loại bỏ `.git`, `node_modules`, `.env`, `docs`.
* Viết `docker-compose.yml` để chạy toàn bộ stack (API + Worker + Web + Postgres + Redis) kiểm tra mượt mà ở local.

### 1.3. Quét lỗ hổng Container ngay tại local
```powershell
docker build -t pulseguard-api:local ./services/api
trivy image --severity HIGH,CRITICAL pulseguard-api:local
```

**Nghiệm thu Phase 1:**
- `docker compose up` chạy thành công; thêm được 1 URL (vd `https://google.com`), worker tự ping và status page hiển thị `UP` + latency.
- `trivy image` không còn lỗi `CRITICAL`.
- `docker run --rm pulseguard-api:local id` (hoặc inspect user) xác nhận container **không chạy bằng root**.

---

## Phase 2: Hạ tầng bằng Terraform — Infrastructure as Code (Ngày 5–8)

### 2.1. Cấu trúc Terraform Modules
Trong repo `pulseguard-infra-gitops/terraform/`:
* `modules/vpc`: VPC, Public/Private subnets (2 AZ), IGW, NAT Gateway (có biến `single_nat_gateway = true` để tiết kiệm).
* `modules/eks` *(Track AWS EKS)*: EKS Cluster, Managed Node Group dùng Spot/On-Demand (`t3.medium`), OIDC Provider cho IRSA, EKS Addons (`vpc-cni`, `coredns`, `kube-proxy`, `aws-ebs-csi-driver`).
* `modules/ecr`: ECR Repositories (`monitor-api`, `probe-worker`, `status-web`) kèm Lifecycle Policy (chỉ giữ 10 image mới nhất để tiết kiệm phí lưu trữ) và `scan_on_push = true`.
* `modules/secrets`: AWS Secrets Manager lưu DB password, Telegram bot token + IAM Role cho External Secrets Operator.
* `environments/dev` và `environments/prod`: Gọi lại các module trên với biến cấu hình khác nhau (tách state key riêng trên S3).

> **Lưu ý cho Budget Track (k3s):** Nếu muốn tiết kiệm tối đa, tạo thêm `modules/k3s-ec2` dựng 1 EC2 `t3.medium` kèm `user_data` tự động cài k3s + Cloudflare Tunnel (không tốn tiền EKS Control Plane và ALB). Bạn vẫn có thể giữ nguyên code `modules/eks` và chạy `terraform plan` + `infracost` để chứng minh năng lực EKS!

### 2.2. Kiểm tra chất lượng & chi phí Terraform trước khi apply
```powershell
terraform fmt -check -recursive
terraform validate
checkov -d terraform/ --compact
infracost breakdown --path terraform/environments/dev
```

### 2.3. Triển khai & lấy quyền truy cập Cluster
```powershell
cd terraform/environments/dev
terraform init
terraform plan -out=tfplan
terraform apply tfplan
aws eks update-kubeconfig --region ap-southeast-1 --name pulseguard-dev
kubectl get nodes
```

**Nghiệm thu Phase 2:**
- `kubectl get nodes` thấy các node `Ready`.
- `terraform plan` chạy lại lần 2 báo `No changes. Your infrastructure matches the configuration.` (chứng minh tính idempotent, không drift).

---

## Phase 3: CI Pipeline & DevSecOps với GitHub Actions (Ngày 9–11)

Thiết lập 2 workflow chính trong `pulseguard-app/.github/workflows/` và 1 workflow hạ tầng trong `pulseguard-infra-gitops/.github/workflows/`:

### 3.1. App CI Pipeline (`ci.yml`)
1. **Trigger:** Pull Request vào `main` và Push lên `main`.
2. **Job 1 — Security & Code Quality (chạy song song):**
   * `gitleaks`: Quét toàn bộ commit tìm API key/password bị lộ.
   * `lint & unit-test`: Chạy `golangci-lint` + `go test -race -cover` (hoặc `ruff` + `pytest`).
   * Upload coverage report.
3. **Job 2 — Build & Container Security (chỉ build & scan trên PR; chỉ push trên `main`):**
   * Xác thực AWS bằng `aws-actions/configure-aws-credentials@v4` dùng **OIDC**.
   * Build Docker image với Buildx cache.
   * Chạy **Trivy** (`exit-code: '1'` nếu có lỗ hổng `CRITICAL`).
   * Sinh **SBOM** (Software Bill of Materials) bằng `anchore/sbom-action` và đính kèm làm artifact.
   * Push image lên ECR với tag `<git-sha-short>` (tuyệt đối không chỉ dùng tag `:latest` trên prod).
4. **Job 3 — GitOps Manifest Update (chỉ chạy khi merge vào `main`):**
   * Checkout repo `pulseguard-infra-gitops`.
   * Cập nhật image tag trong `environments/dev/values.yaml` (hoặc Kustomize `kustomization.yaml`).
   * Commit & Push tự động (hoặc tạo PR tự động cho `prod`).

### 3.2. Infra CI Pipeline (`terraform.yml`)
* Trên mỗi PR sửa thư mục `terraform/`:
  1. `terraform fmt -check` & `terraform validate`
  2. `checkov` quét lỗi bảo mật hạ tầng (VD: S3 không mã hóa, SG mở port 22).
  3. `terraform plan` và **tự động comment kết quả plan vào PR**.
  4. **Infracost** comment bảng chênh lệch chi phí hàng tháng ngay trên PR!
* Chỉ chạy `terraform apply` khi merge vào `main` (có bước **Manual Approval** qua GitHub Environments cho `prod`).

**Nghiệm thu Phase 3:**
- Chụp ảnh màn hình 1 Pull Request có đủ dấu tích xanh của Test, Gitleaks, Trivy, Checkov và comment báo giá của Infracost.

---

## Phase 4: Kubernetes Production Packaging & GitOps với ArgoCD (Ngày 12–15)

### 4.1. Đóng gói Helm Chart chuẩn Production
Tạo Helm Chart cho `pulseguard` gồm đầy đủ tài nguyên Production:
* **Deployment / Argo Rollout:** Có `livenessProbe`, `readinessProbe`, `startupProbe`, `resources.requests` & `resources.limits`, `securityContext` non-root, `topologySpreadConstraints` (rải pod sang các AZ khác nhau).
* **HorizontalPodAutoscaler (HPA):** Tự scale `monitor-api` từ 2 -> 6 pod khi CPU > 70%.
* **PodDisruptionBudget (PDB):** `minAvailable: 1` để đảm bảo không bao giờ mất dịch vụ khi nâng cấp node.
* **NetworkPolicy:** Default-deny + chỉ mở port cần thiết giữa các service.
* **ExternalSecret:** Lấy mật khẩu DB & Token Telegram từ AWS Secrets Manager.
* **Ingress + cert-manager:** Cấp chứng chỉ TLS HTTPS tự động (Let's Encrypt) + chuyển hướng HTTP -> HTTPS.

### 4.2. Cài đặt ArgoCD & Argo Rollouts
1. Cài ArgoCD vào namespace `argocd` bằng Helm.
2. Áp dụng mô hình **App of Apps** (1 root Application trỏ vào thư mục `argocd/apps/` để quản lý cả app, observability stack và ingress).
3. Cấu hình **Argo Rollouts** cho `monitor-api` với chiến lược **Canary**:
   * Bước 1: Chuyển 20% traffic sang version mới -> chạy `AnalysisTemplate` truy vấn Prometheus trong 2 phút.
   * Bước 2: Nếu tỷ lệ lỗi 5xx < 2% -> tăng lên 50% -> đợi 2 phút -> 100%.
   * Nếu lỗi > 2% -> **tự động Abort & Rollback** về version ổn định.

### 4.3. Demo thực tế Canary + Auto-Rollback
* Cố tình thêm 1 endpoint/flag tạo lỗi 500 ngẫu nhiên ở bản `v1.1-buggy`, đẩy code qua CI -> ArgoCD tự đồng bộ -> Argo Rollouts phát hiện error rate vượt ngưỡng từ Prometheus -> tự động rollback về `v1.0`! **Quay lại đoạn này làm video demo — cực kỳ ăn điểm!**

**Nghiệm thu Phase 4:**
- Giao diện ArgoCD hiển thị toàn bộ app `Synced` & `Healthy`.
- Truy cập được Status Page qua HTTPS có ổ khóa xanh hợp lệ.
- Có ảnh/video chứng minh Canary Rollback tự động.

---

## Phase 5: Full-Stack Observability (Metrics + Logs + Traces + Alerts) (Ngày 16–19)

### 5.1. Cài đặt Stack qua ArgoCD (GitOps)
* **`kube-prometheus-stack`:** Prometheus + Grafana + Alertmanager + Node Exporter + kube-state-metrics.
* **`loki-stack` (hoặc Loki + Promtail/Alloy):** Thu thập toàn bộ JSON log từ container.
* **`tempo` + `opentelemetry-collector`:** Nhận distributed traces từ `monitor-api` và liên kết `trace_id` giữa Logs (Loki) và Traces (Tempo) ngay trên Grafana!

### 5.2. Xây dựng Dashboard & Alerting có giá trị thực tế
1. Tạo `ServiceMonitor` cho `monitor-api` và `probe-worker`.
2. Tự thiết kế 1 Custom Grafana Dashboard tên **"PulseGuard — Golden Signals & Business KPIs"** (export thành file JSON lưu trong Git để tự động provision qua ConfigMap!):
   * Hàng 1: Request Rate (RPS), Error Rate (%), P95/P99 Latency, Active Targets Monitored.
   * Hàng 2: Pod CPU/Memory Utilization, HPA Current vs Desired Replicas, Pod Restarts.
   * Hàng 3: PostgreSQL connections & Redis queue depth.
3. Cấu hình **PrometheusRule** & **Alertmanager** gửi cảnh báo đẹp mắt về **Telegram hoặc Slack**:
   * `HighErrorRate`: 5xx > 2% trong 3 phút.
   * `HighLatencyP95`: P95 > 500ms trong 5 phút.
   * `PodCrashLooping`: Pod restart > 3 lần trong 10 phút.
   * `TargetDown`: Website được theo dõi bị sập > 2 phút.

**Nghiệm thu Phase 5:**
- Trên Grafana, bạn có thể bấm từ 1 dòng log lỗi trong Loki nhảy thẳng sang Trace tương ứng trong Tempo.
- Giả lập 1 lỗi (hoặc tắt 1 pod/target) và nhận được tin nhắn cảnh báo trên Telegram/Slack trong vòng 1–2 phút.

---

## Phase 6: Load Testing, Chaos Drill & Viết Post-mortem (Ngày 20–22)

### 6.1. Chạy Load Test bằng `k6` chứng minh Auto-scaling
* Viết kịch bản `k6` tăng dần tải từ 10 VU -> 100 VU -> 250 VU trong 5 phút đánh vào `monitor-api`.
* Mở song song Grafana và `kubectl get hpa -w`.
* Ghi nhận các số liệu thực tế để đưa vào `README.md` & CV:
  * *Ví dụ:* Hệ thống chịu được 300 RPS với P95 latency 120ms, error rate 0.00%; HPA tự scale từ 2 -> 5 pods trong 45 giây.

### 6.2. Thực hiện 2 kịch bản Chaos / Sự cố thực tế
1. **Pod Failure Drill:** Xóa đột ngột 1 pod `monitor-api` trong lúc đang chạy `k6` -> chứng minh `PDB` + `ReadinessProbe` + `Graceful Shutdown` giúp **0 request bị rớt**.
2. **Incident Simulation & Post-mortem:** Giả lập sự cố cạn Connection Pool DB hoặc Memory Leak gây OOMKilled -> quan sát Alertmanager bắn cảnh báo -> dùng Grafana + Loki khoanh vùng nguyên nhân -> viết 1 tài liệu **`docs/postmortem-001-oomkilled.md`** theo chuẩn SRE của Google (Timeline, Root Cause, Impact, Detection, Action Items phòng ngừa).

**Nghiệm thu Phase 6:**
- Lưu ảnh biểu đồ Grafana lúc HPA đang scale + bảng kết quả `k6` vào thư mục `docs/assets/`.
- Hoàn thiện 1 bài Post-mortem mẫu chuyên nghiệp.

---

## Phase 7: FinOps, Teardown & Đóng gói Portfolio (Ngày 23–25)

### 7.1. Script bật/tắt hạ tầng an toàn (tránh quên tắt gây mất tiền)
* Viết file `scripts/teardown.sh` (hoặc PowerShell `teardown.ps1`):
  1. Xóa các Ingress/LoadBalancer trước (để AWS giải phóng ALB/ENIs tránh lỗi kẹt `terraform destroy` VPC!).
  2. Chạy `terraform destroy -auto-approve`.
  3. Kiểm tra lại trên AWS Billing / Resource Explorer xem còn EBS volume, Elastic IP hoặc NAT Gateway nào sót lại không.

### 7.2. Hoàn thiện trình bày GitHub
* Quay 1 video demo 2–3 phút (OBS Studio / Loom) trình diễn: Push code -> CI chạy -> ArgoCD Canary -> Grafana + k6 scale -> Alert Telegram.
* Nhúng sơ đồ kiến trúc, ảnh chụp Grafana/ArgoCD/Infracost PR và link video vào đầu `README.md`.
