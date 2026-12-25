# Runtime secrets live in SSM Parameter Store as SecureString parameters
# encrypted with the AWS-managed aws/ssm key (Standard tier, no charge).
#
# OpenTofu deliberately does NOT manage these parameters: an
# aws_ssm_parameter resource reads the decrypted value back into state on
# every refresh, which would put the secret in state and require plan roles
# to decrypt it. Values are created and rotated only through the
# `mise run secrets:*` tasks (see RUNBOOK.md), and OpenTofu only knows the
# names, so state, plans, and Lambda environment variables never hold them.
#
# The AWS-managed aws/ssm key policy already lets principals in this account
# decrypt through SSM (kms:ViaService), so the Lambda roles need only
# ssm:GetParameter on the exact parameter ARN and no kms:Decrypt grant.

locals {
  ssm_secret_prefix          = "/micup/${local.environment}"
  auth_secret_parameter_name = "${local.ssm_secret_prefix}/auth-secret"
  auth_secret_parameter_arn  = "arn:aws:ssm:${local.aws_region}:${data.aws_caller_identity.current.account_id}:parameter${local.auth_secret_parameter_name}"

  # X-Origin-Verify value. The API reads it from SSM; CloudFront's
  # api-origin-verify function reads the same value from the KeyValueStore in
  # cloudfront.tf. `mise run secrets:push-origin-verify` copies SSM to the
  # store, so neither copy is ever in OpenTofu state.
  origin_verify_parameter_name = "${local.ssm_secret_prefix}/origin-verify"
  origin_verify_parameter_arn  = "arn:aws:ssm:${local.aws_region}:${data.aws_caller_identity.current.account_id}:parameter${local.origin_verify_parameter_name}"

  # Web Push VAPID P-256 private key (32-byte raw scalar, base64url).
  # Optional until seeded via `mise run secrets:generate vapid-private-key`.
  vapid_private_key_parameter_name = "${local.ssm_secret_prefix}/vapid-private-key"
  vapid_private_key_parameter_arn  = "arn:aws:ssm:${local.aws_region}:${data.aws_caller_identity.current.account_id}:parameter${local.vapid_private_key_parameter_name}"
}
