locals {
  s3_origin_id  = "s3-app-origin"
  api_origin_id = "api-gateway-origin"
}

data "aws_cloudfront_cache_policy" "caching_disabled" {
  name = "Managed-CachingDisabled"
}

data "aws_cloudfront_origin_request_policy" "all_viewer_except_host_header" {
  name = "Managed-AllViewerExceptHostHeader"
}

# Short-lived edge cache for GET /api/v1/events/{id}/queue. Respects origin
# Cache-Control (min_ttl = 0, default_ttl = 0) so only anonymous, non-since
# 200/304 responses cache (s-maxage=3), while ?since= polls and errors stay
# uncached. Keying on Origin preserves per-origin CORS headers while collapsing
# all same-origin venue viewers onto a single shared cache entry.
resource "aws_cloudfront_cache_policy" "public_queue" {
  name        = "micup-${local.environment}-public-queue"
  comment     = "Short-lived edge cache for public event queue polling; respects origin Cache-Control"
  min_ttl     = 0
  default_ttl = 0
  max_ttl     = 10

  parameters_in_cache_key_and_forwarded_to_origin {
    enable_accept_encoding_brotli = true
    enable_accept_encoding_gzip   = true

    cookies_config {
      cookie_behavior = "none"
    }

    headers_config {
      header_behavior = "whitelist"
      headers {
        items = ["Origin"]
      }
    }

    query_strings_config {
      query_string_behavior = "whitelist"
      query_strings {
        items = ["since"]
      }
    }
  }
}

# Forwards origin-verification, viewer IP, and CORS preflight headers to the
# public queue endpoint without forwarding Authorization or cookies.
resource "aws_cloudfront_origin_request_policy" "public_queue" {
  name    = "micup-${local.environment}-public-queue"
  comment = "Forwards X-Origin-Verify, CloudFront-Viewer-Address, and CORS preflight headers for public queue polling"

  cookies_config {
    cookie_behavior = "none"
  }

  headers_config {
    header_behavior = "whitelist"
    headers {
      items = [
        "X-Origin-Verify",
        "CloudFront-Viewer-Address",
        "Access-Control-Request-Method",
        "Access-Control-Request-Headers",
      ]
    }
  }

  query_strings_config {
    query_string_behavior = "none"
  }
}

locals {
  # Same values and origin-override behavior as Managed-SecurityHeadersPolicy,
  # plus a Content-Security-Policy. infra/response-headers.test.mjs
  # (mise run test:edge) checks the pages against these directives, and
  # deploy:smoke checks the live headers.
  csp_common = "object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'self'"
  # Inline style attributes are used by Preact and the Help Center. connect-src
  # adds the bucket host for presigned import uploads and reference downloads.
  site_csp = join("; ", [
    "default-src 'self'",
    "script-src 'self'",
    "style-src 'self' 'unsafe-inline'",
    "img-src 'self' data: blob: https:",
    "font-src 'self'",
    "connect-src 'self' https://${aws_s3_bucket.app.bucket_regional_domain_name}",
    "worker-src 'self'",
    "manifest-src 'self'",
    local.csp_common,
    "upgrade-insecure-requests",
  ])
  # Swagger UI loads its pinned, SRI-checked bundle from unpkg and injects styles.
  swagger_ui_source = "https://unpkg.com/swagger-ui-dist@5.36.0/"
  swagger_csp = join("; ", [
    "default-src 'self'",
    "script-src 'self' ${local.swagger_ui_source}",
    "style-src 'self' 'unsafe-inline' ${local.swagger_ui_source}",
    "img-src 'self' data: https:",
    "font-src 'self' data:",
    "connect-src 'self'",
    local.csp_common,
    "upgrade-insecure-requests",
  ])
}

resource "aws_cloudfront_response_headers_policy" "security" {
  for_each = {
    site    = local.site_csp
    swagger = local.swagger_csp
  }
  name    = "micup-${local.environment}-${each.key}-security"
  comment = "Managed-SecurityHeadersPolicy values plus the ${each.key} Content-Security-Policy"

  security_headers_config {
    content_security_policy {
      content_security_policy = each.value
      override                = true
    }
    content_type_options {
      override = true
    }
    frame_options {
      frame_option = "SAMEORIGIN"
      override     = false
    }
    referrer_policy {
      referrer_policy = "strict-origin-when-cross-origin"
      override        = false
    }
    strict_transport_security {
      access_control_max_age_sec = 31536000
      override                   = false
    }
    xss_protection {
      protection = true
      mode_block = true
      override   = false
    }
  }
}

resource "aws_cloudfront_function" "spa_rewrite" {
  name    = "micup-${local.environment}-spa-rewrite"
  runtime = "cloudfront-js-2.0"
  comment = "Canonical redirects (www, /index.html, /why/, /docs), prerendered / and /why, Help Center rewrite, SPA fallback"
  publish = true
  code    = file("${path.module}/functions/spa-rewrite.js")
}

# Holds only the origin-verify key, written out of band by
# `mise run secrets:push-origin-verify`. OpenTofu manages the store, never its
# keys, so the secret stays out of state and plans.
resource "aws_cloudfront_key_value_store" "origin_verify" {
  name    = "micup-${local.environment}-origin-verify"
  comment = "X-Origin-Verify value for API requests (seeded from SSM, not managed by OpenTofu)"
}

resource "aws_cloudfront_function" "api_origin_verify" {
  name                         = "micup-${local.environment}-api-origin-verify"
  runtime                      = "cloudfront-js-2.0"
  comment                      = "Adds X-Origin-Verify from the KeyValueStore to API requests"
  publish                      = true
  code                         = file("${path.module}/functions/api-origin-verify.js")
  key_value_store_associations = [aws_cloudfront_key_value_store.origin_verify.arn]
}

resource "aws_cloudfront_distribution" "site" {
  enabled             = true
  is_ipv6_enabled     = true
  default_root_object = "index.html"
  comment             = "MicUp static website & API (${local.environment})"
  aliases             = ["${local.domain_name}", "www.${local.domain_name}"]

  origin {
    domain_name              = aws_s3_bucket.app.bucket_regional_domain_name
    origin_id                = local.s3_origin_id
    origin_access_control_id = aws_cloudfront_origin_access_control.oac.id
  }

  origin {
    domain_name = replace(aws_apigatewayv2_api.http.api_endpoint, "/^https?:///", "")
    origin_id   = local.api_origin_id

    custom_origin_config {
      http_port              = 80
      https_port             = 443
      origin_protocol_policy = "https-only"
      origin_ssl_protocols   = ["TLSv1.2"]
    }
  }

  # Placed before /api/* so public show queue polls collapse at the edge
  # instead of hitting API Gateway, Lambda, and Aurora DSQL per venue viewer.
  ordered_cache_behavior {
    path_pattern           = "/api/v1/events/*/queue"
    target_origin_id       = local.api_origin_id
    viewer_protocol_policy = "redirect-to-https"

    allowed_methods = ["GET", "HEAD", "OPTIONS"]
    cached_methods  = ["GET", "HEAD"]
    compress        = true

    cache_policy_id            = aws_cloudfront_cache_policy.public_queue.id
    origin_request_policy_id   = aws_cloudfront_origin_request_policy.public_queue.id
    response_headers_policy_id = aws_cloudfront_response_headers_policy.security["site"].id

    function_association {
      event_type   = "viewer-request"
      function_arn = aws_cloudfront_function.api_origin_verify.arn
    }
  }

  ordered_cache_behavior {
    path_pattern           = "/api/*"
    target_origin_id       = local.api_origin_id
    viewer_protocol_policy = "redirect-to-https"

    allowed_methods = ["GET", "HEAD", "OPTIONS", "PUT", "POST", "PATCH", "DELETE"]
    cached_methods  = ["GET", "HEAD"]
    compress        = true

    # AllViewerExceptHostHeader forwards CloudFront-Viewer-Address and the
    # X-Origin-Verify header the function adds.
    cache_policy_id            = data.aws_cloudfront_cache_policy.caching_disabled.id
    origin_request_policy_id   = data.aws_cloudfront_origin_request_policy.all_viewer_except_host_header.id
    response_headers_policy_id = aws_cloudfront_response_headers_policy.security["site"].id

    function_association {
      event_type   = "viewer-request"
      function_arn = aws_cloudfront_function.api_origin_verify.arn
    }
  }

  ordered_cache_behavior {
    path_pattern           = "/catalogs/*"
    target_origin_id       = local.s3_origin_id
    viewer_protocol_policy = "redirect-to-https"

    allowed_methods = ["GET", "HEAD", "OPTIONS"]
    cached_methods  = ["GET", "HEAD"]
    compress        = true

    # AWS Managed CachingOptimized policy for immutable static catalog assets
    cache_policy_id            = "658327ea-f89d-4fab-a63d-7e88639e58f6"
    response_headers_policy_id = aws_cloudfront_response_headers_policy.security["site"].id
  }

  ordered_cache_behavior {
    path_pattern           = "/reference/*"
    target_origin_id       = local.s3_origin_id
    viewer_protocol_policy = "redirect-to-https"

    allowed_methods = ["GET", "HEAD", "OPTIONS"]
    cached_methods  = ["GET", "HEAD"]
    compress        = true

    # AWS Managed CachingOptimized policy for immutable static reference assets
    cache_policy_id            = "658327ea-f89d-4fab-a63d-7e88639e58f6"
    response_headers_policy_id = aws_cloudfront_response_headers_policy.security["site"].id
  }

  # Only the API reference page may load scripts from unpkg.
  ordered_cache_behavior {
    path_pattern           = "/swagger.html"
    target_origin_id       = local.s3_origin_id
    viewer_protocol_policy = "redirect-to-https"
    allowed_methods        = ["GET", "HEAD", "OPTIONS"]
    cached_methods         = ["GET", "HEAD"]
    compress               = true

    # AWS Managed CachingOptimized policy, as for the default behavior
    cache_policy_id            = "658327ea-f89d-4fab-a63d-7e88639e58f6"
    response_headers_policy_id = aws_cloudfront_response_headers_policy.security["swagger"].id

    function_association {
      event_type   = "viewer-request"
      function_arn = aws_cloudfront_function.spa_rewrite.arn
    }
  }

  default_cache_behavior {
    target_origin_id       = local.s3_origin_id
    viewer_protocol_policy = "redirect-to-https"
    allowed_methods        = ["GET", "HEAD", "OPTIONS"]
    cached_methods         = ["GET", "HEAD"]
    compress               = true

    # AWS Managed CachingOptimized policy
    cache_policy_id            = "658327ea-f89d-4fab-a63d-7e88639e58f6"
    response_headers_policy_id = aws_cloudfront_response_headers_policy.security["site"].id

    function_association {
      event_type   = "viewer-request"
      function_arn = aws_cloudfront_function.spa_rewrite.arn
    }
  }

  # Disable default 10s negative caching for 403/5xx errors so transient origin
  # failures or origin-verify rotations never stick at the edge on cached routes.
  dynamic "custom_error_response" {
    for_each = toset(["403", "500", "502", "503", "504"])
    content {
      error_code            = tonumber(custom_error_response.value)
      error_caching_min_ttl = 0
    }
  }

  viewer_certificate {
    acm_certificate_arn      = aws_acm_certificate_validation.cert.certificate_arn
    ssl_support_method       = "sni-only"
    minimum_protocol_version = "TLSv1.2_2021"
  }

  restrictions {
    geo_restriction {
      restriction_type = "none"
    }
  }

  tags = {
    Name = "micup-${local.environment}-distribution"
  }
}
