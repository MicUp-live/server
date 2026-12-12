# Dead-letter queue alarms.
#
# Messages land in a DLQ only after maxReceiveCount (3) failed attempts and are
# retained 14 days, so any visible message needs operator recovery (RUNBOOK
# "Dead-letter queue alarms"). The alarms have no SNS action yet: the alert
# topic and its email subscription were deferred on 2026-12-11 (parked branch
# feat/cloudwatch-sns-alarms). They show in the CloudWatch console and count
# toward the account's 10 free standard alarms.

locals {
  alarmed_dlqs = {
    catalog_build = aws_sqs_queue.catalog_build_dlq.name
    import_jobs   = aws_sqs_queue.import_jobs_dlq.name
  }
}

resource "aws_cloudwatch_metric_alarm" "dlq_not_empty" {
  for_each = local.alarmed_dlqs

  alarm_name          = "micup-${var.environment}-${replace(each.key, "_", "-")}-dlq-not-empty"
  alarm_description   = "Dead-letter queue ${each.value} holds failed messages that need manual recovery."
  comparison_operator = "GreaterThanThreshold"
  evaluation_periods  = 1
  metric_name         = "ApproximateNumberOfMessagesVisible"
  namespace           = "AWS/SQS"
  period              = 300
  statistic           = "Maximum"
  threshold           = 0
  treat_missing_data  = "notBreaching"
  dimensions          = { QueueName = each.value }
}
