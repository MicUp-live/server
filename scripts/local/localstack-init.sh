#!/usr/bin/env bash

# Provision the AWS-shaped local dependencies used by MicUp. LocalStack runs
# this script after its edge service is ready; every operation is idempotent so
# restarting the container does not destroy local data.
set -euo pipefail

region="${AWS_DEFAULT_REGION:-us-east-2}"
endpoint="http://127.0.0.1:4566"
bucket="${CATALOG_ASSET_BUCKET:-micup-app-local}"
ses_identity="${SES_IDENTITY:-noreply@micup.live}"

aws_local() {
  AWS_PAGER="" aws --endpoint-url "$endpoint" --region "$region" "$@"
}

ensure_bucket() {
  if ! aws_local s3api head-bucket --bucket "$bucket" >/dev/null 2>&1; then
    aws_local s3api create-bucket \
      --bucket "$bucket" \
      --create-bucket-configuration "LocationConstraint=$region" >/dev/null
  fi
  aws_local s3api put-bucket-cors \
    --bucket "$bucket" \
    --cors-configuration '{
      "CORSRules": [{
        "AllowedOrigins": [
          "http://localhost:3000",
          "http://localhost:5173",
          "http://127.0.0.1:3000",
          "http://127.0.0.1:5173"
        ],
        "AllowedMethods": ["GET", "HEAD", "PUT"],
        "AllowedHeaders": ["*"],
        "ExposeHeaders": ["ETag", "Content-Length", "Content-Type", "Content-Disposition"],
        "MaxAgeSeconds": 900
      }]
    }' >/dev/null
}

ensure_email_identity() {
  # LocalStack Community implements the SES API (the v1 API), while SESv2 is a
  # paid-only emulation feature. The application uses a log sender by default
  # in development, but provisioning a classic identity keeps CLI/manual mail
  # tests local and makes startup independent of SESv2 coverage.
  aws_local ses verify-email-identity --email-address "$ses_identity" >/dev/null
}

echo "[micup-local] provisioning S3 bucket $bucket"
ensure_bucket
echo "[micup-local] provisioning SES identity $ses_identity"
ensure_email_identity
echo "[micup-local] LocalStack AWS-shaped services are ready"
