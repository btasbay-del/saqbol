# Remote state in S3 with native lock files (Terraform >= 1.10, no DynamoDB
# lock table needed). Bucket/key/region are supplied per environment:
#
#   terraform init -backend-config=environments/dev.backend.hcl
#
# Create the bucket once with terraform/bootstrap (see docs/setup-guide.md).
terraform {
  backend "s3" {}
}
