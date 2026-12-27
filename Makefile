.PHONY: help dev down logs test build-web helm-lint tf-validate infracost load-test chaos-drill k3d-up teardown

help:
	@echo "PulseGuard DevOps & SRE Commands:"
	@echo "  make dev          - Start full local stack (Docker Compose + Grafana/Loki/Tempo/Prometheus)"
	@echo "  make down         - Stop and remove local Docker Compose containers"
	@echo "  make test         - Run Go -race unit tests for monitor-api and probe-worker"
	@echo "  make build-web    - Type-check and build status-web React bundle"
	@echo "  make helm-lint    - Lint Helm chart and validate dev/prod manifests"
	@echo "  make tf-validate  - Run terraform fmt -check and terraform validate on all environments"
	@echo "  make infracost    - Estimate monthly AWS costs across dev, prod, and budget-k3s"
	@echo "  make load-test    - Run k6 HPA stress test against http://localhost:8080"
	@echo "  make chaos-drill  - Run k6 zero-downtime pod failure test"
	@echo "  make k3d-up       - Provision local k3d cluster with ArgoCD + Argo Rollouts"
	@echo "  make teardown     - Safely tear down ephemeral AWS EKS dev infrastructure"

dev:
	docker compose up --build -d

down:
	docker compose down -v

logs:
	docker compose logs -f monitor-api probe-worker

test:
	cd services/monitor-api && go mod tidy && go vet ./... && go test -v -race ./...
	cd services/probe-worker && go mod tidy && go vet ./... && go test -v -race ./...

build-web:
	cd services/status-web && npm install --no-audit --no-fund && npm run build

helm-lint:
	helm lint charts/pulseguard
	helm template pulseguard charts/pulseguard -f environments/dev/values.yaml > /dev/null
	helm template pulseguard charts/pulseguard -f environments/prod/values.yaml > /dev/null

tf-validate:
	terraform fmt -check -recursive terraform
	for dir in terraform/bootstrap terraform/environments/dev terraform/environments/prod terraform/environments/budget-k3s; do \
		(cd $$dir && terraform init -backend=false -input=false && terraform validate); \
	done

infracost:
	infracost breakdown --config-file infracost.yml

load-test:
	k6 run -e BASE_URL=$${BASE_URL:-http://localhost:8080} tests/load/stress-test.js

chaos-drill:
	k6 run -e BASE_URL=$${BASE_URL:-http://localhost:8080} tests/load/pod-failure-drill.js

k3d-up:
	bash scripts/local-k3d-setup.sh

teardown:
	bash scripts/teardown.sh dev ap-southeast-1
