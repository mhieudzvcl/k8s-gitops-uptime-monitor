resource "aws_kms_key" "secrets" {
  description             = "KMS key for PulseGuard ${var.environment} Secrets Manager encryption"
  deletion_window_in_days = 14
  enable_key_rotation     = true
}

resource "aws_secretsmanager_secret" "app" {
  name                    = "pulseguard/${var.environment}/app-secrets"
  description             = "Application database and webhook credentials for PulseGuard (${var.environment})"
  kms_key_id              = aws_kms_key.secrets.arn
  recovery_window_in_days = 7
}

# Least-privilege IRSA Role for External Secrets Operator
data "aws_iam_policy_document" "eso_assume" {
  statement {
    effect  = "Allow"
    actions = ["sts:AssumeRoleWithWebIdentity"]

    principals {
      type        = "Federated"
      identifiers = [var.oidc_provider_arn]
    }

    condition {
      test     = "StringEquals"
      variable = "${var.oidc_provider_url}:sub"
      values   = ["system:serviceaccount:${var.namespace}:${var.service_account_name}"]
    }

    condition {
      test     = "StringEquals"
      variable = "${var.oidc_provider_url}:aud"
      values   = ["sts.amazonaws.com"]
    }
  }
}

resource "aws_iam_role" "eso" {
  name               = "pulseguard-${var.environment}-eso-irsa-role"
  assume_role_policy = data.aws_iam_policy_document.eso_assume.json
}

data "aws_iam_policy_document" "eso_read_secret" {
  statement {
    effect = "Allow"
    actions = [
      "secretsmanager:GetSecretValue",
      "secretsmanager:DescribeSecret"
    ]
    resources = [aws_secretsmanager_secret.app.arn]
  }

  statement {
    effect    = "Allow"
    actions   = ["kms:Decrypt"]
    resources = [aws_kms_key.secrets.arn]
  }
}

resource "aws_iam_role_policy" "eso_read_secret" {
  name   = "read-pulseguard-secret"
  role   = aws_iam_role.eso.id
  policy = data.aws_iam_policy_document.eso_read_secret.json
}
