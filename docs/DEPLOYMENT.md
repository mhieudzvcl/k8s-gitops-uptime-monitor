# Tài liệu Triển khai & Vận hành Thực tế — PulseGuard (`k8s-gitops-uptime-monitor`)

> **Repository:** https://github.com/mhieudzvcl/k8s-gitops-uptime-monitor  
> **Cập nhật lần cuối:** 2026-12-27  
> **Trạng thái hệ thống:** Đã hoàn thiện 100% mã nguồn, hạ tầng IaC, GitOps, Full-Stack Observability, DevSecOps CI/CD và tài liệu SRE.

---

## 1. Bảng Tổng hợp Trạng thái Hoàn thiện (Phase 0 -> Phase 7)

| Phase | Hạng mục triển khai | Thành phần / File thực tế trong Repo | Trạng thái |
| :--- | :--- | :--- | :---: |
| **Phase 0** | Bootstrap State S3 + DynamoDB Lock + AWS OIDC + Repo Hygiene | `terraform/bootstrap/`, `.gitignore`, `.gitleaks.toml`, `.checkov.yaml`, `docs/adr/ADR-001..006.md` | ✅ Hoàn tất |
| **Phase 1** | 3 Microservices (Go 1.25 + React/TS) & Container Hardening | `services/monitor-api/` (singleflight, OTel, Prometheus, `-race` tests), `services/probe-worker/` (HTTP/TLS prober, anti-flap tests, Telegram/Slack), `services/status-web/` (SVG sparkline, unprivileged Nginx `:8080`) | ✅ Hoàn tất |
| **Phase 2** | Infrastructure as Code (Modular AWS EKS + Budget k3s) | `terraform/modules/{vpc,eks,ecr,secrets,k3s-ec2}`, `terraform/environments/{dev,prod,budget-k3s}`, `infracost.yml` | ✅ Hoàn tất |
| **Phase 3** | DevSecOps CI/CD Pipelines (GitHub Actions + OIDC) | `.github/workflows/ci.yml` (Gitleaks, Go tests, React build, Helm lint, Trivy 0 CRITICAL CVEs, SPDX SBOM, GHCR/ECR OIDC), `.github/workflows/terraform.yml` (`fmt`, `validate`, Checkov, Infracost) | ✅ Hoàn tất |
| **Phase 4** | Production Helm Chart & GitOps (ArgoCD + Argo Rollouts) | `charts/pulseguard/` (Rollout Canary, AnalysisTemplate, HPA CPU+Memory, PDB, NetworkPolicy, ExternalSecret, Ingress TLS, ServiceMonitor), `argocd/` (AppProject, App-of-Apps, cert-manager, ClusterIssuers), `environments/{dev,prod}/values.yaml` | ✅ Hoàn tất |
| **Phase 5** | Full-Stack Observability (Metrics + Logs + Traces + Alerts) | `monitoring/dashboards/pulseguard-golden-signals.json`, `monitoring/alerts/{pulseguard-rules.yaml,alertmanager-config.yaml,grafana-dashboard-configmap.yaml}`, `argocd/apps/observability.yaml` (Prometheus, Grafana, Loki, Promtail, Tempo, OTel Collector) | ✅ Hoàn tất |
| **Phase 6** | Load Testing, Chaos Engineering & SRE Post-mortem | `tests/load/{stress-test.js,pod-failure-drill.js}`, `scripts/{chaos-pod-kill.ps1,canary-demo.ps1}`, `docs/postmortems/postmortem-001-oomkilled.md` | ✅ Hoàn tất |
| **Phase 7** | FinOps Automation & Portfolio Packaging | `scripts/{deploy-aws.ps1,teardown.ps1,teardown.sh,local-k3d-setup.sh}`, `Makefile`, `README.md`, `docs/DEPLOYMENT.md` | ✅ Hoàn tất |

---

## 2. Chế độ 1 — Triển khai Local Full-Stack bằng Docker Compose (`$0`)

Chế độ này dựng trọn bộ **11 container** trên máy cá nhân: PostgreSQL 16 (kèm seed targets), Redis 7, `monitor-api`, `probe-worker`, `status-web`, OpenTelemetry Collector, Tempo, Loki, Promtail, Prometheus và Grafana (đã provision sẵn datasources + dashboard 4 Golden Signals).

### 2.1. Khởi chạy
```powershell
Copy-Item .env.example .env
docker compose up --build -d
docker compose ps
```
*(Hoặc dùng `make dev` trên Linux/macOS/WSL).*

### 2.2. Kiểm tra nghiệm thu
| Dịch vụ | Địa chỉ truy cập | Kiểm tra nhanh |
| :--- | :--- | :--- |
| **Status Page UI** | `http://localhost:3000` | Thấy trạng thái `All Systems Operational`, 3 endpoint mẫu, biểu đồ latency sparkline và form thêm URL mới |
| **Monitor API** | `http://localhost:8080/api/v1/status` | Trả về JSON trạng thái tổng hợp (`X-Cache: MISS` lần đầu, `HIT` trong 10s tiếp theo) |
| **API Probes & Metrics** | `http://localhost:8080/healthz`, `/readyz`, `/metrics` | `/healthz` = 200, `/readyz` xác nhận Postgres + Redis `ok`, `/metrics` có `http_requests_total` |
| **Probe Worker Metrics** | `http://localhost:8081/metrics` | Có `pulseguard_target_up`, `pulseguard_target_latency_ms`, `pulseguard_target_ssl_expiry_days` |
| **Grafana Dashboard** | `http://localhost:3001` | Đăng nhập `admin` / `pulseguard_dev_password` -> mở folder **PulseGuard** -> Dashboard **4 Golden Signals** |
| **Loki -> Tempo Correlation** | Grafana Explore -> Loki | Lọc `{container="pulseguard-monitor-api"}`, bấm trực tiếp link `TraceID` trong dòng JSON log để nhảy sang distributed trace trong Tempo |
| **Prometheus** | `http://localhost:9090/targets` | Cả 2 target `monitor-api` và `probe-worker` ở trạng thái `UP` |

### 2.3. Thêm endpoint mới qua API
```powershell
Invoke-RestMethod -Method Post -Uri "http://localhost:8080/api/v1/targets" `
  -ContentType "application/json" `
  -Body '{"name":"Kubernetes Website","url":"https://kubernetes.io","interval_seconds":30,"timeout_seconds":10}'
```

### 2.4. Dừng & dọn dẹp local
```powershell
docker compose down -v
```

---

## 3. Chế độ 2 — Triển khai Local Kubernetes + GitOps (`k3d` + ArgoCD + Argo Rollouts, `$0`)

Dùng để chạy đầy đủ kiến trúc Kubernetes + GitOps + Canary Rollout mà không tốn chi phí AWS:

```bash
bash scripts/local-k3d-setup.sh
```

Script sẽ tự động:
1. Tạo cụm `k3d` (`1 server + 2 agents`), mở cổng `8080/8443` qua NGINX Ingress Controller.
2. Cài đặt **ArgoCD** và **Argo Rollouts**.
3. Apply `argocd/project.yaml` và `argocd/root-app.yaml` (App-of-Apps) để tự đồng bộ ứng dụng `pulseguard-dev`, stack Observability (`kube-prometheus-stack`, `loki`, `promtail`, `tempo`, `otel-collector`), `external-secrets` và `cert-manager`.

Truy cập giao diện ArgoCD:
```bash
kubectl -n argocd port-forward svc/argocd-server 8088:443
# Mở https://localhost:8088 (user: admin, password in ra cuối script)
```

---

## 4. Chế độ 3 — Triển khai Production AWS EKS bằng Terraform & GitOps

> [!IMPORTANT]
> **Nguyên tắc FinOps:** Luôn bật AWS Billing Budget (`$10/tháng`) trước khi chạy `terraform apply` và chạy `scripts/teardown.ps1` ngay sau buổi lab/demo để chi phí chỉ ~`$1.50 - $3.00`/buổi.

### 4.1. Bước 1 — Bootstrap Remote State (S3 + DynamoDB) & AWS OIDC (chạy 1 lần duy nhất)
```powershell
aws sts get-caller-identity
cd terraform/bootstrap
terraform init
terraform apply
```
Lưu lại 3 giá trị output:
- `tfstate_bucket_name` (dùng để mở comment block `backend "s3"` trong `terraform/environments/dev/main.tf` và `prod/main.tf`)
- `tflock_dynamodb_table` (`pulseguard-tflock`)
- `github_actions_role_arn` (dùng cho GitHub OIDC CI/CD)

### 4.2. Bước 2 — Cấu hình GitHub Actions Variables & Secrets (cho CI/CD tự động đầy đủ)
Vào **GitHub Repo -> Settings -> Secrets and variables -> Actions**:

| Loại | Tên | Giá trị / Mục đích |
| :--- | :--- | :--- |
| **Variable** | `AWS_OIDC_ROLE_ARN` | ARN của role `github-actions-pulseguard-role` từ bước Bootstrap (bật ECR push + Terraform Plan không cần Access Key tĩnh) |
| **Variable** | `ENABLE_INFRACOST` | `true` (bật tự động comment báo giá Infracost trên mỗi PR sửa `terraform/`) |
| **Variable** | `ENABLE_GITOPS_AUTO_BUMP` | `true` (tùy chọn: tự động bump image tag mới trong `environments/dev/values.yaml` sau khi push lên `main`) |
| **Secret** | `INFRACOST_API_KEY` | API key miễn phí từ `infracost.io` |

### 4.3. Bước 3 — Dựng cụm EKS & Bootstrap ArgoCD
```powershell
pwsh scripts/deploy-aws.ps1 -Environment dev -AwsRegion ap-southeast-1 -InstallArgoCD
```
*(Thay `-Environment prod` cho môi trường Production Multi-AZ NAT + On-Demand nodes).*

### 4.4. Bước 4 — Nạp Secret thật vào AWS Secrets Manager & bật TLS cert-manager
```powershell
aws secretsmanager put-secret-value `
  --region ap-southeast-1 `
  --secret-id "pulseguard/prod/app-secrets" `
  --secret-string '{"DATABASE_URL":"postgres://...","REDIS_ADDR":"...","REDIS_PASSWORD":"","TELEGRAM_BOT_TOKEN":"...","TELEGRAM_CHAT_ID":"...","SLACK_WEBHOOK_URL":""}'

# Apply ClusterIssuers cho HTTPS tự động (Let's Encrypt)
kubectl apply -f argocd/cluster-issuers.yaml
```
External Secrets Operator sẽ tự đồng bộ qua **IRSA** (không có secret nào nằm trong Git).

### 4.5. Bước 5 — Hủy hạ tầng an toàn (FinOps Teardown)
```powershell
pwsh scripts/teardown.ps1 -Environment dev -AwsRegion ap-southeast-1
```
Script tự động xóa toàn bộ Ingress/LoadBalancer trước (tránh treo VPC vì ENI/ALB), chạy `terraform destroy -auto-approve`, và kiểm tra lại EBS volume, Elastic IP, NAT Gateway còn sót lại trên AWS.

---

## 5. Chế độ 4 — Triển khai Budget Track Always-On (`k3s` + Cloudflare Tunnel)

Dành cho bản demo chạy live 24/7 gắn trực tiếp lên CV với chi phí thấp (~`$5 - $15`/tháng, không tốn EKS Control Plane hay ALB):

```powershell
cd terraform/environments/budget-k3s
terraform init
terraform apply -var="cloudflare_tunnel_token=<YOUR_CF_TUNNEL_TOKEN>"
```
Instance EC2 không mở port 22 SSH ra internet — kết nối quản trị an toàn qua **AWS SSM Session Manager**:
```powershell
aws ssm start-session --target $(terraform output -raw k3s_instance_id) --region ap-southeast-1
```

---

## 6. Kịch bản Kiểm thử SRE (Canary Auto-Rollback, k6 Load Test & Chaos Drill)

### 6.1. Demo Canary Rollout & Tự động Rollback qua Prometheus
1. Chạy tải nền để Prometheus thu thập metric HTTP 5xx:
   ```powershell
   k6 run -e BASE_URL=https://status.pulseguard.example.com tests/load/pod-failure-drill.js
   ```
2. Chạy script tiêm lỗi 35% (`CHAOS_ERROR_RATE=0.35`) vào bản canary:
   ```powershell
   pwsh scripts/canary-demo.ps1 -Namespace pulseguard -ChaosErrorRate 0.35
   ```
3. Quan sát **Argo Rollouts** chuyển 20% traffic sang canary -> `AnalysisTemplate` (`success-rate-check`) truy vấn Prometheus thấy tỷ lệ thành công `< 98%` -> **tự động Abort & Rollback** về bản stable.

### 6.2. Kiểm thử chịu tải HPA Auto-Scaling (`k6`)
```powershell
# Terminal 1: theo dõi HPA mở rộng từ 2 -> 6 pods (theo CPU 70% hoặc Memory 80%)
kubectl get hpa -n pulseguard -w

# Terminal 2: chạy kịch bản tăng tải 50 -> 150 -> 200 VUs
k6 run -e BASE_URL=https://status.pulseguard.example.com tests/load/stress-test.js
```

### 6.3. Diễn tập Chaos Engineering (Xóa Pod đang chạy — 0% rớt request)
```powershell
# Terminal 1: tải liên tục 40 VUs trong 3 phút, threshold rate==0 (không rớt request nào)
k6 run -e BASE_URL=https://status.pulseguard.example.com tests/load/pod-failure-drill.js

# Terminal 2: xóa tuần tự 3 pod monitor-api đang phục vụ traffic
pwsh scripts/chaos-pod-kill.ps1 -Namespace pulseguard -Iterations 3 -DelaySeconds 30
```
Kết hợp `PodDisruptionBudget` (`minAvailable: 1`) + `readinessProbe` + `preStop` sleep 5s + Go `SIGTERM` graceful shutdown đảm bảo **0.00% dropped requests**.

---

## 7. Xác minh CI/CD Thực tế trên GitHub Actions

Mọi thay đổi đẩy lên `main` hoặc mở Pull Request đều tự động đi qua 2 pipeline DevSecOps:
1. **`CI - Build, Security Scan & GitOps Sync` (`.github/workflows/ci.yml`):**
   - Gitleaks secret scanning -> Go 1.25 `go vet` & `go test -race` (`monitor-api` + `probe-worker`) -> Node 22 `tsc && vite build` (`status-web`) -> `helm lint` & `helm template` (`dev` + `prod`).
   - Multi-stage non-root Docker build -> **Trivy scan (`0 CRITICAL CVEs`)** -> **SPDX SBOM** artifact -> Push image lên **GHCR** (`ghcr.io/mhieudzvcl/k8s-gitops-uptime-monitor/{monitor-api,probe-worker,status-web}`) và tùy chọn đồng bộ **Amazon ECR** qua AWS OIDC.
2. **`Infrastructure CI - Terraform Validate, Checkov & Infracost` (`.github/workflows/terraform.yml`):**
   - `terraform fmt -check -recursive` -> `terraform validate` trên cả 4 workspace (`bootstrap`, `dev`, `prod`, `budget-k3s`) -> **Checkov IaC Security Scan** (`0 failed checks`) -> Infracost FinOps PR comment & OIDC `terraform plan`.
