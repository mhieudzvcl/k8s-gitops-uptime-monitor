#!/usr/bin/env bash
set -euo pipefail

CLUSTER_NAME="pulseguard-local"

echo "=== [1/4] Creating local k3d Kubernetes cluster ==="
k3d cluster create "${CLUSTER_NAME}" \
  --servers 1 \
  --agents 2 \
  -p "8080:80@loadbalancer" \
  -p "8443:443@loadbalancer" \
  --k3s-arg "--disable=traefik@server:0"

echo "=== [2/4] Installing NGINX Ingress Controller ==="
helm repo add ingress-nginx https://kubernetes.github.io/ingress-nginx
helm repo add argo https://argoproj.github.io/argo-helm
helm repo update

helm upgrade --install ingress-nginx ingress-nginx/ingress-nginx \
  --namespace ingress-nginx --create-namespace --wait

echo "=== [3/4] Installing ArgoCD & Argo Rollouts ==="
helm upgrade --install argocd argo/argo-cd \
  --namespace argocd --create-namespace --wait

helm upgrade --install argo-rollouts argo/argo-rollouts \
  --namespace argo-rollouts --create-namespace --wait

echo "=== [4/4] Applying PulseGuard AppProject and Root App-of-Apps ==="
kubectl apply -f argocd/project.yaml
kubectl apply -f argocd/root-app.yaml

echo "Local k3d GitOps environment ready!"
echo "ArgoCD initial admin password:"
kubectl -n argocd get secret argocd-initial-admin-secret -o jsonpath="{.data.password}" | base64 -d && echo
