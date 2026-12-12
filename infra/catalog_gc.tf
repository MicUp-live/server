# Automated weekly catalog garbage collection (and the hourly expired-row sweep below).
# Purges unreferenced immutable S3 assets, orphan prefixes, stale import files,
# and expired catalog version / import job records.

resource "aws_cloudwatch_log_group" "catalog_gc" {
  name              = "/aws/lambda/micup-${var.environment}-catalog-gc"
  retention_in_days = 7
}

resource "aws_lambda_function" "catalog_gc" {
  function_name    = "micup-${var.environment}-catalog-gc"
  role             = aws_iam_role.catalog_gc_exec.arn
  handler          = "bootstrap"
  runtime          = "provided.al2023"
  architectures    = ["arm64"]
  filename         = "${path.module}/../dist/catalog-gc.zip"
  source_code_hash = fileexists("${path.module}/../dist/catalog-gc.zip") ? filebase64sha256("${path.module}/../dist/catalog-gc.zip") : null
  memory_size      = 512
  timeout          = 120

  environment {
    variables = merge({
      APP_ENV              = "production"
      CATALOG_ASSET_BUCKET = aws_s3_bucket.app.id
      GC_GRACE_PERIOD      = "24h"
      GC_DRY_RUN           = "false"
    }, local.dsql_lambda_env)
  }

  depends_on = [aws_cloudwatch_log_group.catalog_gc, aws_iam_role_policy.catalog_gc_policy]
}

resource "aws_cloudwatch_event_rule" "catalog_gc" {
  name                = "micup-${var.environment}-catalog-gc"
  description         = "Trigger catalog garbage collection weekly on Sunday at 03:00 UTC"
  schedule_expression = "cron(0 3 ? * SUN *)"
}

resource "aws_cloudwatch_event_target" "catalog_gc" {
  rule      = aws_cloudwatch_event_rule.catalog_gc.name
  target_id = "catalog-gc"
  arn       = aws_lambda_function.catalog_gc.arn
}

# Hourly expired-row sweep (M1): ended shows past retention with their
# requests, then expired requests, auth/WebAuthn sessions, idempotency records,
# and rate-limit buckets, in 500-row DSQL transactions. It reuses the catalog-gc
# function, role, and DSQL connection; the input selects the task.
resource "aws_cloudwatch_event_rule" "expired_row_sweep" {
  name                = "micup-${var.environment}-expired-row-sweep"
  description         = "Delete rows past expires_at hourly via catalog-gc"
  schedule_expression = "rate(1 hour)"
}

resource "aws_cloudwatch_event_target" "expired_row_sweep" {
  rule      = aws_cloudwatch_event_rule.expired_row_sweep.name
  target_id = "expired-row-sweep"
  arn       = aws_lambda_function.catalog_gc.arn
  input     = jsonencode({ task = "sweep-expired" })
}

resource "aws_lambda_permission" "expired_row_sweep_schedule" {
  statement_id  = "AllowEventBridgeExpiredRowSweep"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.catalog_gc.function_name
  principal     = "events.amazonaws.com"
  source_arn    = aws_cloudwatch_event_rule.expired_row_sweep.arn
}

resource "aws_lambda_permission" "catalog_gc_schedule" {
  statement_id  = "AllowEventBridgeCatalogGC"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.catalog_gc.function_name
  principal     = "events.amazonaws.com"
  source_arn    = aws_cloudwatch_event_rule.catalog_gc.arn
}
