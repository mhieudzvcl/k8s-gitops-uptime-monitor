variable "aws_region" {
  description = "AWS region for PulseGuard production environment"
  type        = string
  default     = "ap-southeast-1"
}

variable "cluster_name" {
  description = "EKS cluster name for production"
  type        = string
  default     = "pulseguard-prod"
}
