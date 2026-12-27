variable "name" {
  description = "Resource name prefix (e.g. pulseguard-dev)"
  type        = string
}

variable "cluster_name" {
  description = "EKS cluster name for subnet discovery tags"
  type        = string
}

variable "vpc_cidr" {
  description = "CIDR block for the VPC"
  type        = string
  default     = "10.0.0.0/16"
}

variable "availability_zones" {
  description = "List of two Availability Zones for Multi-AZ deployment"
  type        = list(string)
  default     = ["ap-southeast-1a", "ap-southeast-1b"]
}

variable "public_subnet_cidrs" {
  description = "CIDR blocks for Public Subnets (ALB / NAT Gateway)"
  type        = list(string)
  default     = ["10.0.1.0/24", "10.0.2.0/24"]
}

variable "private_app_subnet_cidrs" {
  description = "CIDR blocks for Private App Subnets (EKS worker nodes)"
  type        = list(string)
  default     = ["10.0.11.0/24", "10.0.12.0/24"]
}

variable "private_data_subnet_cidrs" {
  description = "CIDR blocks for isolated Private Data Subnets (RDS / Redis)"
  type        = list(string)
  default     = ["10.0.21.0/24", "10.0.22.0/24"]
}

variable "single_nat_gateway" {
  description = "Use a single NAT Gateway in dev to minimize FinOps spend"
  type        = bool
  default     = true
}

variable "aws_region" {
  description = "AWS region for VPC endpoints"
  type        = string
  default     = "ap-southeast-1"
}
