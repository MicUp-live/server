locals {
  aws_region  = "us-east-2"
  environment = "production"
  domain_name = "micup.live"
}

provider "aws" {
  region              = local.aws_region
  allowed_account_ids = ["223662764170"]

  default_tags {
    tags = {
      Project     = "MicUp"
      Environment = local.environment
      ManagedBy   = "OpenTofu"
    }
  }
}

# CloudFront viewer certificates must reside in us-east-1 (N. Virginia)
provider "aws" {
  alias               = "us-east-1"
  region              = "us-east-1"
  allowed_account_ids = ["223662764170"]

  default_tags {
    tags = {
      Project     = "MicUp"
      Environment = local.environment
      ManagedBy   = "OpenTofu"
    }
  }
}
