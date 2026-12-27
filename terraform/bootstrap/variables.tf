variable "aws_region" {
  description = "AWS region for state bucket, lock table, and OIDC setup"
  type        = string
  default     = "ap-southeast-1"
}

variable "state_bucket_prefix" {
  description = "Prefix for the Terraform remote state S3 bucket"
  type        = string
  default     = "pulseguard-tfstate"
}

variable "lock_table_name" {
  description = "DynamoDB table name for Terraform state locking"
  type        = string
  default     = "pulseguard-tflock"
}

variable "github_repository" {
  description = "GitHub owner/repo allowed to assume the OIDC IAM role"
  type        = string
  default     = "mhieudzvcl/k8s-gitops-uptime-monitor"
}
