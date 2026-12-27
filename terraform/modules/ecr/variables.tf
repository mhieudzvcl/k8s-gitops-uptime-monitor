variable "repository_names" {
  description = "List of ECR repository names to provision"
  type        = list(string)
  default = [
    "pulseguard/monitor-api",
    "pulseguard/probe-worker",
    "pulseguard/status-web"
  ]
}

variable "max_image_count" {
  description = "Maximum number of images retained per repository for FinOps cost control"
  type        = number
  default     = 10
}
