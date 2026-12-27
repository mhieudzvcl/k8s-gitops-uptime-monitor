# Security Policy

## Defense-in-Depth Architecture
PulseGuard enforces layered security controls across CI/CD, Infrastructure as Code, container images, and Kubernetes runtime:

1. **Zero Static Cloud Credentials:** GitHub Actions authenticates to AWS exclusively via short-lived OIDC tokens (`sts:AssumeRoleWithWebIdentity`).
2. **Secret Hygiene:** Gitleaks scans every commit and Pull Request. Production runtime secrets are stored in KMS-encrypted AWS Secrets Manager and synced into Kubernetes via External Secrets Operator using least-privilege IRSA.
3. **Container Hardening:** All Go services run on `gcr.io/distroless/static-debian12:nonroot`; `status-web` runs on `nginxinc/nginx-unprivileged` (UID `101`, port `8080`). Containers enforce `runAsNonRoot: true`, `allowPrivilegeEscalation: false`, `capabilities.drop: ["ALL"]`, and `seccompProfile: RuntimeDefault`.
4. **Supply Chain & Vulnerability Gating:** CI pipelines block merges on `CRITICAL` Trivy CVEs, publish SPDX SBOM artifacts, and enforce Checkov IaC security checks on Terraform.
5. **Network Segmentation:** Kubernetes `NetworkPolicy` applies default-deny ingress in the `pulseguard` namespace with explicit least-privilege port allowances.

## Reporting a Vulnerability
Please report suspected security issues responsibly by opening a private security advisory on GitHub at:
https://github.com/mhieudzvcl/k8s-gitops-uptime-monitor/security/advisories/new
