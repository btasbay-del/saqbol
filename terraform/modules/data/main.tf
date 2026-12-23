# Storage: one DynamoDB table (single-table design) holding checks, the
# response cache, statistics counters and the rate limiter.

resource "aws_dynamodb_table" "this" {
  name         = "${var.name}-table"
  billing_mode = var.billing_mode
  hash_key     = "pk"
  range_key    = "sk"

  # Provisioned 10/10 stays inside the always-free 25 RCU / 25 WCU.
  read_capacity  = var.billing_mode == "PROVISIONED" ? var.read_capacity : null
  write_capacity = var.billing_mode == "PROVISIONED" ? var.write_capacity : null

  attribute {
    name = "pk"
    type = "S"
  }
  attribute {
    name = "sk"
    type = "S"
  }

  # Checks (30 d), cache entries (7 d) and rate-limiter windows expire automatically.
  ttl {
    attribute_name = "ttl"
    enabled        = true
  }

  point_in_time_recovery {
    enabled = var.enable_pitr
  }

  server_side_encryption {
    enabled = true # AWS-owned key: encrypted at rest, no KMS charges
  }

  deletion_protection_enabled = var.deletion_protection
}
