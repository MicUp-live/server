# AWS Lambda Backend for MicUp.live API
# Runs ARM64 Go on AWS Graviton2 with zero idle compute cost.

data "aws_caller_identity" "current" {}

# AUTH_SECRET now lives only in the SSM SecureString named in secrets.tf. The
# old generated value is dropped from state without destroying anything (a
# random_password has no remote object). Keep this block until every
# environment has applied it; see RUNBOOK.md "SSM cutover".
removed {
  from = random_password.auth_secret

  lifecycle {
    destroy = false
  }
}

# IAM Role for Lambda
resource "aws_iam_role" "lambda_exec" {
  name = "micup-${local.environment}-lambda-exec"

  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Action = "sts:AssumeRole"
        Effect = "Allow"
        Principal = {
          Service = "lambda.amazonaws.com"
        }
      }
    ]
  })

  tags = {
    Name = "micup-${local.environment}-lambda-exec"
  }
}

# IAM Policy for API Lambda (SES, S3 catalogs/imports/reference, SSM secrets, API logs)
resource "aws_iam_role_policy" "lambda_policy" {
  name = "micup-${local.environment}-lambda-policy"
  role = aws_iam_role.lambda_exec.id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      # CloudWatch Logging
      {
        Effect = "Allow"
        Action = [
          "logs:CreateLogStream",
          "logs:PutLogEvents"
        ]
        Resource = [
          "${aws_cloudwatch_log_group.lambda.arn}:*"
        ]
      },
      # SES sending, only as the verified micup.live domain identity
      {
        Effect = "Allow"
        Action = [
          "ses:SendEmail",
          "ses:SendRawEmail"
        ]
        Resource = [aws_sesv2_email_identity.domain.arn]
      },
      # List bucket for asset checks
      {
        Effect = "Allow"
        Action = [
          "s3:ListBucket"
        ]
        Resource = [aws_s3_bucket.app.arn]
      },
      # Immutable public catalog assets, import manifests, and reference archives
      {
        Effect = "Allow"
        Action = [
          "s3:PutObject",
          "s3:GetObject",
          "s3:DeleteObject"
        ]
        Resource = ["${aws_s3_bucket.app.arn}/catalogs/*", "${aws_s3_bucket.app.arn}/imports/*", "${aws_s3_bucket.app.arn}/reference/*", "${aws_s3_bucket.app.arn}/private/*"]
      },
      # Read the AUTH_SECRET, origin-verify, and VAPID SecureStrings at cold start (see secrets.tf)
      {
        Effect   = "Allow"
        Action   = ["ssm:GetParameter"]
        Resource = [local.auth_secret_parameter_arn, local.origin_verify_parameter_arn, local.vapid_private_key_parameter_arn]
      }
    ]
  })
}

# CloudWatch Log Group with 7-day retention (Free Tier safe)
resource "aws_cloudwatch_log_group" "lambda" {
  name              = "/aws/lambda/micup-${local.environment}-api"
  retention_in_days = 7

  tags = {
    Name = "micup-${local.environment}-api-logs"
  }
}

# The Go ARM64 Lambda Function
resource "aws_lambda_function" "api" {
  function_name = "micup-${local.environment}-api"
  role          = aws_iam_role.lambda_exec.arn
  handler       = "bootstrap"
  runtime       = "provided.al2023"
  architectures = ["arm64"]

  filename         = "${path.module}/../dist/lambda.zip"
  source_code_hash = fileexists("${path.module}/../dist/lambda.zip") ? filebase64sha256("${path.module}/../dist/lambda.zip") : null

  memory_size = 1024
  timeout     = 29

  environment {
    variables = merge({
      APP_ENV                  = "production"
      PUBLIC_BASE_URL          = "https://${local.domain_name}"
      WEBAUTHN_RP_ID           = local.domain_name
      WEBAUTHN_ORIGINS         = "https://${local.domain_name},https://www.${local.domain_name}"
      AUTH_SECRET_PARAM        = local.auth_secret_parameter_name
      CORS_ALLOW_ORIGIN        = "https://${local.domain_name},https://www.${local.domain_name},https://player.${local.domain_name}"
      CATALOG_ASSET_BUCKET     = aws_s3_bucket.app.id
      DEVELOPER_KEY_SCOPE_MODE = "enforce"
      ORIGIN_VERIFY_PARAM      = local.origin_verify_parameter_name
      ORIGIN_VERIFY_MODE       = "enforce"
      VAPID_PRIVATE_KEY_PARAM  = local.vapid_private_key_parameter_name
      VAPID_SUBJECT            = "mailto:contact@${local.domain_name}"
      PORT                     = "8080"
    }, local.dsql_lambda_env)
  }

  depends_on = [
    aws_cloudwatch_log_group.lambda,
    aws_iam_role_policy.lambda_policy
  ]

  tags = {
    Name = "micup-${local.environment}-api"
  }
}

# Daily maintenance trigger (expired-row sweep + interrupted account-deletion
# recovery) routed to the single API Lambda.
resource "aws_cloudwatch_event_rule" "maintenance" {
  name                = "micup-${local.environment}-maintenance"
  description         = "Run daily expired-row sweep and deleting-account recovery on the API Lambda"
  schedule_expression = "rate(1 day)"

  tags = {
    Name = "micup-${local.environment}-maintenance"
  }
}

resource "aws_cloudwatch_event_target" "maintenance" {
  rule      = aws_cloudwatch_event_rule.maintenance.name
  target_id = "micup-${local.environment}-api-maintenance"
  arn       = aws_lambda_function.api.arn
  input     = jsonencode({ action = "maintenance" })
}

resource "aws_lambda_permission" "eventbridge_maintenance" {
  statement_id  = "AllowExecutionFromEventBridgeMaintenance"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.api.function_name
  principal     = "events.amazonaws.com"
  source_arn    = aws_cloudwatch_event_rule.maintenance.arn
}
