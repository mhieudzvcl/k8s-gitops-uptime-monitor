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
  #   key            = "dev/terraform.tfstate"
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
      Environment = "dev"
      ManagedBy   = "terraform"
    }
  }
}

module "vpc" {
  source = "../../modules/vpc"

  name               = "pulseguard-dev"
  cluster_name       = var.cluster_name
  aws_region         = var.aws_region
  single_nat_gateway = true # FinOps optimization for dev
}

module "eks" {
  source = "../../modules/eks"

  cluster_name       = var.cluster_name
  private_subnet_ids = module.vpc.private_app_subnet_ids
  capacity_type      = "SPOT"
  instance_types     = ["t3.medium"]
  desired_size       = 2
  min_size           = 1
  max_size           = 4
}

module "ecr" {
  source = "../../modules/ecr"

  max_image_count = 10
}

module "secrets" {
  source = "../../modules/secrets"

  environment       = "dev"
  oidc_provider_arn = module.eks.oidc_provider_arn
  oidc_provider_url = module.eks.oidc_provider_url
}
