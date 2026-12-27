output "cluster_name" {
  value = module.eks.cluster_name
}

output "cluster_endpoint" {
  value = module.eks.cluster_endpoint
}

output "ecr_repository_urls" {
  value = module.ecr.repository_urls
}

output "eso_role_arn" {
  value = module.secrets.eso_role_arn
}

output "secret_name" {
  value = module.secrets.secret_name
}
