variable "name" {
  description = "Prefix for budget k3s EC2 resources"
  type        = string
  default     = "pulseguard-k3s"
}

variable "vpc_id" {
  description = "VPC ID where the k3s node runs"
  type        = string
}

variable "subnet_id" {
  description = "Subnet ID for the k3s EC2 instance"
  type        = string
}

variable "instance_type" {
  description = "EC2 instance type for lightweight k3s cluster"
  type        = string
  default     = "t3.medium"
}

variable "cloudflare_tunnel_token" {
  description = "Optional Cloudflare Tunnel token for zero-ALB public HTTPS exposure"
  type        = string
  default     = ""
  sensitive   = true
}
