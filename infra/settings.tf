// FIND DOCUMENTATION (General): https://developer.hashicorp.com/terraform/language/block/terraform#complete-configuration
terraform {
  required_version = "~> 1.6"
  // FIND DOCUMENTATION (AWS): https://registry.terraform.io/providers/hashicorp/aws/latest
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.75.0"
    }
  }
  // FIND DOCUMENTATION (S3): https://developer.hashicorp.com/terraform/language/backend#partial-configuration
  backend "s3" {
    key          = "yashiro/terraform.tfstate"
    region       = "eu-north-1"
    encrypt      = true
    use_lockfile = true
  }
}

provider "aws" {
  region = "eu-central-1"

}
