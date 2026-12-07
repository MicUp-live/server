# Automated weekly Karaoke Version (Recisio) incremental catalog updater.
# Reads existing reference/catalogs/providers/karaoke-version.json.gz, merges new tracks
# from karaokenews.html and sitemap-kv-en-recent-karaoke.xml, and updates manifest.json.

resource "aws_cloudwatch_log_group" "kv_catalog_updater" {
  name              = "/aws/lambda/micup-${var.environment}-kv-catalog-updater"
  retention_in_days = 30
}

resource "aws_iam_role" "kv_catalog_updater_exec" {
  name               = "micup-${var.environment}-kv-catalog-updater-exec"
  assume_role_policy = local.lambda_assume_role_policy
  tags               = { Name = "micup-${var.environment}-kv-catalog-updater-exec" }
}

resource "aws_iam_role_policy" "kv_catalog_updater_policy" {
  name = "micup-${var.environment}-kv-catalog-updater-policy"
  role = aws_iam_role.kv_catalog_updater_exec.id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Effect   = "Allow"
        Action   = ["logs:CreateLogStream", "logs:PutLogEvents"]
        Resource = ["${aws_cloudwatch_log_group.kv_catalog_updater.arn}:*"]
      },
      {
        Effect   = "Allow"
        Action   = ["s3:ListBucket"]
        Resource = [aws_s3_bucket.app.arn]
        Condition = {
          StringLike = {
            "s3:prefix" = ["reference/catalogs/*"]
          }
        }
      },
      {
        Effect = "Allow"
        Action = ["s3:GetObject", "s3:PutObject"]
        Resource = [
          "${aws_s3_bucket.app.arn}/reference/catalogs/manifest.json",
          "${aws_s3_bucket.app.arn}/reference/catalogs/providers/karaoke-version.json.gz",
          "${aws_s3_bucket.app.arn}/reference/catalogs/_state/*"
        ]
      },
      {
        Effect   = "Allow"
        Action   = ["cloudfront:CreateInvalidation"]
        Resource = [aws_cloudfront_distribution.site.arn]
      }
    ]
  })
}

resource "aws_lambda_function" "kv_catalog_updater" {
  function_name    = "micup-${var.environment}-kv-catalog-updater"
  role             = aws_iam_role.kv_catalog_updater_exec.arn
  handler          = "bootstrap"
  runtime          = "provided.al2023"
  architectures    = ["arm64"]
  filename         = "${path.module}/../dist/kv-catalog-updater.zip"
  source_code_hash = fileexists("${path.module}/../dist/kv-catalog-updater.zip") ? filebase64sha256("${path.module}/../dist/kv-catalog-updater.zip") : null
  memory_size      = 512
  timeout          = 300

  environment {
    variables = {
      REFERENCE_S3_BUCKET        = aws_s3_bucket.app.id
      CLOUDFRONT_DISTRIBUTION_ID = aws_cloudfront_distribution.site.id
      DRY_RUN                    = "false"
    }
  }

  depends_on = [
    aws_cloudwatch_log_group.kv_catalog_updater,
    aws_iam_role_policy.kv_catalog_updater_policy,
  ]
}

resource "aws_cloudwatch_event_rule" "kv_catalog_updater" {
  name                = "micup-${var.environment}-kv-catalog-updater"
  description         = "Refresh Karaoke Version catalog weekly on Wednesday at 07:30 UTC"
  schedule_expression = "cron(30 7 ? * WED *)"
}

resource "aws_cloudwatch_event_target" "kv_catalog_updater" {
  rule      = aws_cloudwatch_event_rule.kv_catalog_updater.name
  target_id = "kv-catalog-updater"
  arn       = aws_lambda_function.kv_catalog_updater.arn
}

resource "aws_lambda_permission" "kv_catalog_updater_schedule" {
  statement_id  = "AllowEventBridgeKVCatalogUpdater"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.kv_catalog_updater.function_name
  principal     = "events.amazonaws.com"
  source_arn    = aws_cloudwatch_event_rule.kv_catalog_updater.arn
}
