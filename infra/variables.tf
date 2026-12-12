variable "aws_region" {
  type        = string
  description = "AWS region for primary resources"
  default     = "us-east-2"
}

variable "environment" {
  type        = string
  description = "Deployment environment name"
  default     = "production"
}

variable "budget_project_filter" {
  type        = bool
  description = "Limit the budget to Project=MicUp after the cost allocation tag appears in billing data."
  default     = false
}

variable "domain_name" {
  type        = string
  description = "Primary domain name for the application"
  default     = "micup.live"
}

variable "include_subdomains" {
  type        = bool
  description = "Whether to include wildcard subdomains in ACM certificate"
  default     = true
}

variable "developer_key_scope_mode" {
  type        = string
  description = "Developer-key scope rollout mode: report logs would-deny requests; enforce returns 403."
  default     = "enforce"

  validation {
    condition     = contains(["report", "enforce"], var.developer_key_scope_mode)
    error_message = "developer_key_scope_mode must be report or enforce."
  }
}

variable "origin_verify_mode" {
  type        = string
  description = "API origin check: report trusts CloudFront-Viewer-Address only with X-Origin-Verify; enforce also returns 403 without it. Switch to enforce after seeding the secret (RUNBOOK Origin verification)."
  default     = "report"

  validation {
    condition     = contains(["report", "enforce"], var.origin_verify_mode)
    error_message = "origin_verify_mode must be report or enforce."
  }
}

variable "dsql_deletion_protection" {
  type        = bool
  description = "Enable deletion protection on the Aurora DSQL cluster."
  default     = true
}
