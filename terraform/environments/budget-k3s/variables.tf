variable "aws_region" {
  description = "AWS region for the always-on budget k3s cluster"
  type        = string
  default     = "ap-southeast-1"
}

variable "instance_type" {
  description = "EC2 instance size"
  type        = string
  default     = "t3.medium"
}

variable "cloudflare_tunnel_token" {
  description = "Cloudflare Tunnel token for HTTPS ingress without ALB cost"
  type        = string
  default     = ""
  sensitive   = true
}
