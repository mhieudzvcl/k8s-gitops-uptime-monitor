terraform {
  required_version = ">= 1.9.0"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 5.75"
    }
    tls = {
      source  = "hashicorp/tls"
      version = "~> 4.0"
    }
  }

  # Uncomment after running terraform/bootstrap to enable S3 + DynamoDB state locking
  # backend "s3" {
  #   bucket         = "pulseguard-tfstate-<AWS_ACCOUNT_ID>"
  #   key            = "prod/terraform.tfstate"
  #   region         = "ap-southeast-1"
  #   dynamodb_table = "pulseguard-tflock"
  #   encrypt        = true
  # }
}

provider "aws" {
  region = var.aws_region

  default_tags {
    tags = {
      Project     = "pulseguard"
      Environment = "prod"
      ManagedBy   = "terraform"
    }
  }
}

module "vpc" {
  source = "../../modules/vpc"

  name               = "pulseguard-prod"
  cluster_name       = var.cluster_name
  aws_region         = var.aws_region
  single_nat_gateway = false # Full Multi-AZ NAT HA for production
}

module "eks" {
  source = "../../modules/eks"

  cluster_name       = var.cluster_name
  private_subnet_ids = module.vpc.private_app_subnet_ids
  capacity_type      = "ON_DEMAND"
  instance_types     = ["t3.medium"]
  desired_size       = 3
  min_size           = 2
  max_size           = 6
}

module "ecr" {
  source = "../../modules/ecr"

  max_image_count = 10
}

module "secrets" {
  source = "../../modules/secrets"

  environment       = "prod"
  oidc_provider_arn = module.eks.oidc_provider_arn
  oidc_provider_url = module.eks.oidc_provider_url
}
