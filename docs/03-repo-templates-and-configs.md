# 03 — Cấu trúc Repo & Bộ Template Cấu hình Sẵn sàng Triển khai

Dưới đây là cấu trúc thư mục và các file mẫu cốt lõi đã áp dụng đầy đủ best practices (non-root, OIDC, security scanning, HPA, NetworkPolicy, Canary Rollout, k6). Bạn có thể copy trực tiếp để dựng khung dự án.

---

## 1. Cấu trúc thư mục đề xuất

```text
pulseguard-app/
├── services/
│   ├── monitor-api/          # Go / FastAPI REST API + /metrics + OTel
│   │   ├── Dockerfile
│   │   └── ...
│   ├── probe-worker/         # Worker ping HTTP/SSL + Alert webhook
│   │   ├── Dockerfile
│   │   └── ...
│   └── status-web/           # React/Vite Status Page + Nginx unprivileged
│       ├── Dockerfile
│       └── nginx.conf
├── tests/
│   └── load/
│       └── stress-test.js    # k6 Load Test script
├── docker-compose.yml
└── .github/
    └── workflows/
        └── ci.yml

pulseguard-infra-gitops/
├── terraform/
│   ├── bootstrap/            # S3 state bucket + DynamoDB lock + OIDC
│   ├── modules/
│   │   ├── vpc/
│   │   ├── eks/
│   │   ├── ecr/
│   │   └── secrets/
│   └── environments/
│       ├── dev/
│       └── prod/
├── charts/
│   └── pulseguard/           # Helm chart (Rollout, Service, HPA, PDB, NetworkPolicy, ExternalSecret)
├── environments/
│   ├── dev/values.yaml
│   └── prod/values.yaml
├── argocd/
│   ├── root-app.yaml         # App of Apps
│   └── apps/
│       ├── pulseguard-prod.yaml
│       └── observability.yaml
├── monitoring/
│   ├── dashboards/pulseguard-golden-signals.json
│   └── alerts/pulseguard-rules.yaml
└── scripts/
    └── teardown.ps1
```

---

## 2. Multi-Stage Dockerfile chuẩn Bảo mật (Ví dụ cho Go Service)

```dockerfile
# Stage 1: Build
FROM golang:1.23-alpine AS builder
WORKDIR /app
RUN apk add --no-cache ca-certificates git
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o /out/monitor-api ./cmd/api

# Stage 2: Minimal Distroless Runtime (Non-root, no shell)
FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=builder /out/monitor-api /app/monitor-api
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/app/monitor-api"]
```

---

## 3. GitHub Actions CI + DevSecOps (OIDC, Gitleaks, Trivy, SBOM, GitOps Bump)

```yaml
# pulseguard-app/.github/workflows/ci.yml
name: CI - Build, Security Scan & GitOps Sync

on:
  pull_request:
    branches: [main]
  push:
    branches: [main]

permissions:
  id-token: write   # Bắt buộc cho AWS OIDC
  contents: read
  security-events: write

env:
  AWS_REGION: ap-southeast-1
  ECR_REPO: pulseguard/monitor-api

jobs:
  secret-and-test:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
        with:
          fetch-depth: 0

      - name: Secret Scan (Gitleaks)
        uses: gitleaks/gitleaks-action@v2
        env:
          GITHUB_TOKEN: ${{ secrets.GITHUB_TOKEN }}

      - name: Setup Go & Run Tests
        uses: actions/setup-go@v5
        with:
          go-version: "1.23"
      - run: go test -race -coverprofile=coverage.out ./...
        working-directory: services/monitor-api

  build-scan-push:
    needs: secret-and-test
    runs-on: ubuntu-latest
    outputs:
      image_tag: ${{ steps.meta.outputs.sha_short }}
    steps:
      - uses: actions/checkout@v4

      - name: Set short SHA
        id: meta
        run: echo "sha_short=$(git rev-parse --short HEAD)" >> "$GITHUB_OUTPUT"

      - name: Configure AWS Credentials via OIDC
        uses: aws-actions/configure-aws-credentials@v4
        with:
          role-to-assume: ${{ secrets.AWS_OIDC_ROLE_ARN }}
          aws-region: ${{ env.AWS_REGION }}

      - name: Login to Amazon ECR
        id: login-ecr
        uses: aws-actions/amazon-ecr-login@v2

      - name: Build Docker Image (Local load for scan)
        uses: docker/build-push-action@v6
        with:
          context: ./services/monitor-api
          load: true
          tags: ${{ steps.login-ecr.outputs.registry }}/${{ env.ECR_REPO }}:${{ steps.meta.outputs.sha_short }}

      - name: Trivy Vulnerability Scan (Fail on CRITICAL)
        uses: aquasecurity/trivy-action@0.28.0
        with:
          image-ref: ${{ steps.login-ecr.outputs.registry }}/${{ env.ECR_REPO }}:${{ steps.meta.outputs.sha_short }}
          format: table
          exit-code: "1"
          ignore-unfixed: true
          severity: CRITICAL

      - name: Push Image to ECR (main only)
        if: github.event_name == 'push' && github.ref == 'refs/heads/main'
        run: |
          docker push ${{ steps.login-ecr.outputs.registry }}/${{ env.ECR_REPO }}:${{ steps.meta.outputs.sha_short }}

  update-gitops:
    needs: build-scan-push
    if: github.event_name == 'push' && github.ref == 'refs/heads/main'
    runs-on: ubuntu-latest
    steps:
      - name: Checkout GitOps Repo
        uses: actions/checkout@v4
        with:
          repository: ${{ github.repository_owner }}/pulseguard-infra-gitops
          token: ${{ secrets.GITOPS_PAT }}

      - name: Bump Image Tag in Dev Values
        run: |
          sed -i 's/tag: .*/tag: "${{ needs.build-scan-push.outputs.image_tag }}"/' environments/dev/values.yaml
          git config user.name "github-actions[bot]"
          git config user.email "github-actions[bot]@users.noreply.github.com"
          git commit -am "chore(dev): bump monitor-api to ${{ needs.build-scan-push.outputs.image_tag }}"
          git push
```

---

## 4. Argo Rollout (Canary Deployment + Tự động Rollback qua Prometheus)

```yaml
apiVersion: argoproj.io/v1alpha1
kind: Rollout
metadata:
  name: monitor-api
  namespace: pulseguard
spec:
  replicas: 3
  revisionHistoryLimit: 3
  selector:
    matchLabels:
      app: monitor-api
  template:
    metadata:
      labels:
        app: monitor-api
    spec:
      securityContext:
        runAsNonRoot: true
        seccompProfile:
          type: RuntimeDefault
      containers:
        - name: monitor-api
          image: <AWS_ACCOUNT_ID>.dkr.ecr.ap-southeast-1.amazonaws.com/pulseguard/monitor-api:latest
          ports:
            - name: http
              containerPort: 8080
          resources:
            requests:
              cpu: 100m
              memory: 128Mi
            limits:
              cpu: 500m
              memory: 256Mi
          securityContext:
            allowPrivilegeEscalation: false
            readOnlyRootFilesystem: true
            capabilities:
              drop: ["ALL"]
          livenessProbe:
            httpGet:
              path: /healthz
              port: http
            initialDelaySeconds: 10
          readinessProbe:
            httpGet:
              path: /readyz
              port: http
            initialDelaySeconds: 5
  strategy:
    canary:
      canaryService: monitor-api-canary
      stableService: monitor-api-stable
      steps:
        - setWeight: 20
        - pause: { duration: 2m }
        - analysis:
            templates:
              - templateName: success-rate-check
        - setWeight: 50
        - pause: { duration: 2m }
        - setWeight: 100
---
apiVersion: argoproj.io/v1alpha1
kind: AnalysisTemplate
metadata:
  name: success-rate-check
  namespace: pulseguard
spec:
  metrics:
    - name: success-rate
      interval: 30s
      count: 3
      successCondition: result[0] >= 0.98
      failureLimit: 1
      provider:
        prometheus:
          address: http://kube-prometheus-stack-prometheus.monitoring.svc:9090
          query: |
            sum(rate(http_requests_total{service="monitor-api",status!~"5.."}[2m]))
            /
            sum(rate(http_requests_total{service="monitor-api"}[2m]))
```

---

## 5. Kubernetes NetworkPolicy (Zero-Trust mặc định chặn tất cả)

```yaml
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: default-deny-ingress
  namespace: pulseguard
spec:
  podSelector: {}
  policyTypes:
    - Ingress
---
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: allow-api-from-ingress-and-prometheus
  namespace: pulseguard
spec:
  podSelector:
    matchLabels:
      app: monitor-api
  policyTypes:
    - Ingress
  ingress:
    - from:
        - namespaceSelector:
            matchLabels:
              kubernetes.io/metadata.name: ingress-nginx
        - namespaceSelector:
            matchLabels:
              kubernetes.io/metadata.name: monitoring
      ports:
        - protocol: TCP
          port: 8080
```

---

## 6. Prometheus Alert Rules mẫu

```yaml
apiVersion: monitoring.coreos.com/v1
kind: PrometheusRule
metadata:
  name: pulseguard-alerts
  namespace: monitoring
spec:
  groups:
    - name: pulseguard.rules
      rules:
        - alert: MonitorApiHighErrorRate
          expr: |
            sum(rate(http_requests_total{service="monitor-api",status=~"5.."}[5m]))
            / sum(rate(http_requests_total{service="monitor-api"}[5m])) > 0.02
          for: 3m
          labels:
            severity: critical
          annotations:
            summary: "Tỷ lệ lỗi 5xx của monitor-api vượt 2%"
            description: "Giá trị hiện tại: {{ $value | humanizePercentage }}."

        - alert: MonitorApiHighLatencyP95
          expr: |
            histogram_quantile(0.95, sum(rate(http_request_duration_seconds_bucket{service="monitor-api"}[5m])) by (le)) > 0.5
          for: 5m
          labels:
            severity: warning
          annotations:
            summary: "Độ trễ P95 của monitor-api vượt 500ms"

        - alert: MonitoredTargetDown
          expr: pulseguard_target_up == 0
          for: 2m
          labels:
            severity: critical
          annotations:
            summary: "Website {{ $labels.url }} đang DOWN"
```

---

## 7. Script Load Test bằng `k6` (Chứng minh HPA & Zero-downtime)

```javascript
// tests/load/stress-test.js
import http from 'k6/http';
import { check, sleep } from 'k6';

export const options = {
  stages: [
    { duration: '1m', target: 50 },   // Ramp-up
    { duration: '2m', target: 150 },  // Peak load -> kích hoạt HPA scale
    { duration: '1m', target: 200 },  // Stress
    { duration: '1m', target: 0 },    // Ramp-down
  ],
  thresholds: {
    http_req_failed: ['rate<0.01'],   // Tỷ lệ lỗi < 1%
    http_req_duration: ['p(95)<500'], // P95 < 500ms
  },
};

export default function () {
  const res = http.get(`${__ENV.BASE_URL}/api/v1/status`);
  check(res, {
    'status is 200': (r) => r.status === 200,
    'latency < 500ms': (r) => r.timings.duration < 500,
  });
  sleep(0.2);
}
```

Cách chạy:
```powershell
k6 run -e BASE_URL=https://status.yourdomain.com tests/load/stress-test.js
```
