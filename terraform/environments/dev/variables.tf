variable "aws_region" {
  description = "AWS region for PulseGuard dev environment"
  type        = string
  default     = "ap-southeast-1"
}

variable "cluster_name" {
  description = "EKS cluster name for dev"
  type        = string
  default     = "pulseguard-dev"
}
