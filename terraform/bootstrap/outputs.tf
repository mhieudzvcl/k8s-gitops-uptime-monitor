output "tfstate_bucket_name" {
  description = "S3 bucket name for Terraform remote state"
  value       = aws_s3_bucket.tfstate.bucket
}

output "tflock_dynamodb_table" {
  description = "DynamoDB table name for Terraform state locking"
  value       = aws_dynamodb_table.tflock.name
}

output "github_actions_role_arn" {
  description = "IAM Role ARN to store as AWS_OIDC_ROLE_ARN in GitHub Actions secrets"
  value       = aws_iam_role.github_actions.arn
}
