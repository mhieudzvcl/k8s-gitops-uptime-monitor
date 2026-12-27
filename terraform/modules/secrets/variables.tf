variable "environment" {
  description = "Environment name (dev or prod)"
  type        = string
}

variable "oidc_provider_arn" {
  description = "EKS OIDC Provider ARN for IRSA trust policy"
  type        = string
}

variable "oidc_provider_url" {
  description = "EKS OIDC Provider URL without https:// prefix"
  type        = string
}

variable "namespace" {
  description = "Kubernetes namespace where ExternalSecret runs"
  type        = string
  default     = "pulseguard"
}

variable "service_account_name" {
  description = "Kubernetes ServiceAccount authorized to read AWS Secrets Manager"
  type        = string
  default     = "pulseguard-eso-sa"
}
