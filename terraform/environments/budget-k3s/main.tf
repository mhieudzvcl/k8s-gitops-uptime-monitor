terraform {
  required_version = ">= 1.9.0"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 5.75"
    }
  }
}

provider "aws" {
  region = var.aws_region

  default_tags {
    tags = {
      Project     = "pulseguard"
      Environment = "budget-k3s"
      ManagedBy   = "terraform"
    }
  }
}

module "vpc" {
  source = "../../modules/vpc"

  name               = "pulseguard-k3s"
  cluster_name       = "pulseguard-k3s"
  aws_region         = var.aws_region
  single_nat_gateway = true
}

module "k3s" {
  source = "../../modules/k3s-ec2"

  name                    = "pulseguard-k3s"
  vpc_id                  = module.vpc.vpc_id
  subnet_id               = module.vpc.private_app_subnet_ids[0]
  instance_type           = var.instance_type
  cloudflare_tunnel_token = var.cloudflare_tunnel_token
}
