# 04 — Hướng dẫn Đưa vào CV, Kịch bản Demo & Bộ Câu hỏi Phỏng vấn

---

## 1. Cách viết vào CV (Chuẩn công thức STAR / XYZ có định lượng)

### Phiên bản Tiếng Anh (Khuyên dùng cho CV IT)
> **PulseGuard — Cloud-Native Uptime Monitoring Platform (AWS, Terraform, Kubernetes, GitOps)** | *GitHub Link • Live/Video Demo*
> * Architected and provisioned a Multi-AZ AWS infrastructure (VPC, EKS, ECR, Secrets Manager) **100% via modular Terraform** with S3/DynamoDB remote state locking, reducing environment bootstrap time from hours to **< 15 minutes**.
> * Engineered a **DevSecOps CI/CD pipeline** using GitHub Actions with **AWS OIDC** (zero static credentials), integrating Gitleaks, Trivy, Checkov, and Infracost PR cost estimation, paired with **ArgoCD & Argo Rollouts** for automated **Canary deployments** and metric-based auto-rollback.
> * Hardened workloads with Distroless non-root containers, Kubernetes `NetworkPolicy` (default-deny), `PodDisruptionBudget`, and External Secrets Operator.
> * Implemented full-stack observability (**Prometheus, Grafana, Loki, OpenTelemetry/Tempo, Alertmanager**) tracking 4 Golden Signals; validated system resilience with **k6 load testing** (sustained **200+ concurrent users**, **0% error rate** during pod termination drills, HPA auto-scaled 2 -> 5 pods in < 60s).

### Phiên bản Tiếng Việt
> **PulseGuard — Hệ thống Giám sát Uptime & Status Page trên Cloud/Kubernetes**
> * Thiết kế và tự động hóa 100% hạ tầng AWS (VPC Multi-AZ, EKS, ECR, Secrets Manager) bằng **Terraform Modules** (S3 Remote State + State Lock), kèm ước tính chi phí tự động bằng **Infracost** trên mỗi Pull Request.
> * Xây dựng pipeline **DevSecOps CI/CD** (GitHub Actions + AWS OIDC không lưu Access Key tĩnh, quét bảo mật Gitleaks/Trivy/Checkov) kết hợp **GitOps (ArgoCD + Argo Rollouts)** hỗ trợ Canary Deployment và tự động Rollback dựa trên metric Prometheus.
> * Triển khai hệ thống giám sát toàn diện (**Prometheus, Grafana, Loki, Tempo, Alertmanager** cảnh báo Telegram/Slack); kiểm thử chịu tải bằng **k6** chứng minh HPA tự động mở rộng không rớt request (`0% error rate`).

---

## 2. Kịch bản quay Video Demo 3 phút (Đặt ngay đầu README.md)

Nhà tuyển dụng không có thời gian dựng lại hệ thống của bạn — một video 3 phút rõ ràng có giá trị hơn 1000 dòng chữ:
* **0:00 – 0:30:** Giới thiệu sơ đồ kiến trúc và vấn đề PulseGuard giải quyết.
* **0:30 – 1:10:** Mở 1 Pull Request trên GitHub cho thấy CI tự động chạy Test, Trivy, Checkov và **Infracost** comment chi phí. Merge PR.
* **1:10 – 1:50:** Chuyển sang giao diện **ArgoCD / Argo Rollouts** đang tự đồng bộ phiên bản mới theo chế độ Canary (kèm 1 đoạn cắt nhanh cảnh bản lỗi tự động Rollback!).
* **1:50 – 2:30:** Mở **Grafana Dashboard** trong lúc chạy `k6` -> thấy RPS tăng, HPA tự scale pod, và chuyển từ Log lỗi trong Loki sang Trace trong Tempo.
* **2:30 – 3:00:** Cho xem tin nhắn cảnh báo bắn về Telegram/Slack và lệnh `terraform destroy` dọn sạch hạ tầng.

---

## 3. Bộ 12 Câu hỏi Phỏng vấn Chuyên sâu (Hay bị hỏi xoáy nhất)

1. **Tại sao bạn chọn GitOps (ArgoCD) thay vì chạy `helm upgrade` trực tiếp trong GitHub Actions?**
   * *Ý trả lời:* Tránh lưu kubeconfig quyền admin vào CI (bảo mật hơn), tự động phát hiện và khắc phục configuration drift, hỗ trợ reconciliation liên tục và dễ audit/rollback bằng Git.
2. **OIDC giữa GitHub Actions và AWS hoạt động như thế nào?**
   * *Ý trả lời:* GitHub tạo một JWT ngắn hạn ký bởi OIDC provider của GitHub (chứa claim về repo, branch, commit). AWS STS xác thực chữ ký JWT qua IAM OIDC Identity Provider và cấp temporary credentials (`AssumeRoleWithWebIdentity`) có thời hạn ngắn, loại bỏ hoàn toàn static Access Key.
3. **Chuyện gì xảy ra nếu 2 người chạy `terraform apply` cùng lúc?**
   * *Ý trả lời:* Nếu không có State Locking, file state sẽ bị ghi đè/hỏng (corruption). Nhờ DynamoDB / S3 native lock, tiến trình thứ 2 sẽ bị chặn và báo lỗi lock cho đến khi tiến trình đầu xong.
4. **Sự khác nhau giữa `livenessProbe`, `readinessProbe` và `startupProbe` là gì? Nếu đặt sai hậu quả ra sao?**
   * *Ý trả lời:* `readinessProbe` quyết định pod có nhận traffic từ Service hay không; `livenessProbe` quyết định kubelet có restart container không; `startupProbe` bảo vệ app khởi động chậm. Nếu dùng check DB cho `livenessProbe`, khi DB lag nhẹ toàn bộ pod API sẽ bị restart dây chuyền (cascading failure) — check DB nên đặt ở `readinessProbe`!
5. **Làm sao bạn đảm bảo Zero-Downtime khi deploy bản mới hoặc khi node bảo trì?**
   * *Ý trả lời:* Kết hợp 4 cơ chế: `readinessProbe` chính xác, xử lý `SIGTERM` (Graceful Shutdown + `preStop` sleep vài giây để kube-proxy/ALB kịp rút endpoint), `PodDisruptionBudget` (`minAvailable >= 1`), và `topologySpreadConstraints` rải pod trên nhiều node/AZ.
6. **Tại sao phải đặt cả `requests` và `limits` cho CPU và Memory? OOMKilled xảy ra khi nào?**
   * *Ý trả lời:* `requests` giúp Scheduler chọn node đủ tài nguyên và làm cơ sở tính % cho HPA. Memory `limits` bị vượt sẽ khiến kernel gửi `SIGKILL` (`OOMKilled` - exit code 137); còn CPU `limits` bị vượt sẽ bị throttle (chậm đi chứ không bị kill).
7. **Nếu một Pod bị `CrashLoopBackOff`, quy trình debug của bạn là gì?**
   * *Ý trả lời:* `kubectl describe pod` (xem Events, Exit Code: 137 là OOM, 1 là lỗi app) -> `kubectl logs <pod> --previous` -> kiểm tra ConfigMap/Secret mount, probe timeout, hoặc quyền file system khi bật `readOnlyRootFilesystem`.
8. **Làm sao bạn bảo vệ Secret khi dùng GitOps (vì mọi thứ đều nằm trong Git)?**
   * *Ý trả lời:* Chỉ commit manifest `ExternalSecret` (chỉ chứa tên/key tham chiếu, không chứa giá trị thật). External Secrets Operator dùng IRSA đọc giá trị thật từ AWS Secrets Manager và tạo K8s Secret trong runtime.
9. **Sự khác biệt giữa Canary Deployment và Blue/Green Deployment?**
   * *Ý trả lời:* Blue/Green dựng song song 100% tài nguyên mới rồi chuyển toàn bộ traffic một phát (tốn gấp đôi tài nguyên, rollback tức thì). Canary chuyển dần 10% -> 20% -> 50% -> 100% kết hợp đo metric thực tế (giảm bán kính ảnh hưởng blast radius).
10. **Làm thế nào để tối ưu dung lượng Docker image và tốc độ build CI?**
    * *Ý trả lời:* Multi-stage build, dùng Distroless/Alpine, sắp xếp layer ít thay đổi lên trên (`go.mod`/`package.json` trước source code) để tận dụng Docker layer cache + Buildx cache trên GitHub Actions.
11. **Nếu Grafana báo Error Rate tăng vọt trên Production, 5 phút đầu tiên bạn làm gì?**
    * *Ý trả lời:* (1) Xác nhận mức độ ảnh hưởng và vừa có deploy nào mới không (check ArgoCD history -> rollback ngay nếu vừa deploy để cầm máu). (2) Lọc log 5xx trong Loki theo `trace_id`, nhảy sang Tempo xem bottleneck ở API hay DB. (3) Kiểm tra Saturation (CPU/RAM/DB connections) và ghi nhận timeline để viết Post-mortem sau khi phục hồi.
12. **Làm sao tối ưu chi phí cho cụm EKS này trong thực tế doanh nghiệp?**
    * *Ý trả lời:* Dùng Spot Instances / Karpenter cho stateless workload, bật VPC Gateway Endpoints cho S3/ECR để giảm tiền data transfer qua NAT Gateway, gộp ALB qua IngressGroup, đặt Lifecycle Policy xóa ảnh ECR cũ, và scale-to-zero môi trường dev/staging ngoài giờ làm việc.
