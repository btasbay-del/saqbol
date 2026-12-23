# SaqBol — root module.
#
#   Browser ─► CloudFront ─┬─ /*     → S3 (static UI, private, OAC)
#                          └─ /v1/*  → API Gateway (HTTP API, throttled)
#   Telegram ─► webhook POST /v1/telegram ─┘
#                                       → Lambda "api" (Go, arm64, private subnets)
#                                           ├─ DynamoDB  (checks, cache, stats, rate limiter) via gateway endpoint
#                                           ├─ SSM Parameter Store (Gemini key, phone pepper)
#                                           └─ NAT instance → Gemini API
#   CloudWatch (logs, metrics, dashboard, alarms) → SNS e-mail · AWS Budgets

locals {
  name = "${var.project}-${var.environment}"

  api_routes = [
    "GET /v1/health",
    "GET /v1/config",
    "POST /v1/check",
    "GET /v1/checks/{id}",
    "POST /v1/feedback/{id}",
    "GET /v1/stats",
    "POST /v1/telegram",
    "POST /v1/phone/check",
    "POST /v1/phone/report",
  ]
}

module "network" {
  source             = "./modules/network"
  name               = local.name
  cidr_block         = var.vpc_cidr
  nat_mode           = var.nat_mode
  nat_instance_type  = var.nat_instance_type
  enable_flow_logs   = var.enable_flow_logs
  log_retention_days = var.log_retention_days
}

module "data" {
  source              = "./modules/data"
  name                = local.name
  billing_mode        = var.dynamodb_billing_mode
  read_capacity       = var.dynamodb_rcu
  write_capacity      = var.dynamodb_wcu
  enable_pitr         = var.enable_pitr
  deletion_protection = var.environment == "prod"
}

module "secrets" {
  source = "./modules/secrets"
  name   = local.name
}

# Least privilege: exactly the actions the function uses, on exact ARNs.
data "aws_iam_policy_document" "api" {
  statement {
    sid       = "Table"
    actions   = ["dynamodb:GetItem", "dynamodb:PutItem", "dynamodb:UpdateItem"]
    resources = [module.data.table_arn]
  }
  statement {
    sid       = "Secrets"
    actions   = ["ssm:GetParameter"]
    resources = [
      module.secrets.gemini_key_param_arn,
      module.secrets.telegram_secret_param_arn,
      module.secrets.phone_pepper_param_arn,
    ]
  }
  statement {
    sid       = "DecryptViaSSM"
    actions   = ["kms:Decrypt"]
    resources = [module.secrets.ssm_kms_key_arn]
    condition {
      test     = "StringEquals"
      variable = "kms:ViaService"
      values   = ["ssm.${var.aws_region}.amazonaws.com"]
    }
  }
}

module "api_fn" {
  source          = "./modules/lambda_function"
  name            = "${local.name}-api"
  description     = "SaqBol: SMS fraud check (rules + Gemini)"
  zip_path        = "${var.build_dir}/api.zip"
  memory_mb       = 256
  timeout_seconds = 29 # API Gateway HTTP integration limit is 30 s
  environment = {
    STAGE            = var.environment
    TABLE_NAME       = module.data.table_name
    GEMINI_KEY_PARAM = module.secrets.gemini_key_param_name
    GEMINI_MODEL     = var.gemini_model
    THINKING_LEVEL   = var.thinking_level
    THINKING_BUDGET  = tostring(var.thinking_budget)
    LLM_RPM          = tostring(var.llm_rpm)
    LLM_RPD          = tostring(var.llm_rpd)
    AI_WAIT_SECONDS  = tostring(var.ai_wait_seconds)

    TELEGRAM_SECRET_PARAM = module.secrets.telegram_secret_param_name
    PHONE_PEPPER_PARAM    = module.secrets.phone_pepper_param_name
  }
  policy_json        = data.aws_iam_policy_document.api.json
  subnet_ids         = module.network.private_subnet_ids
  security_group_ids = module.network.lambda_security_group_ids
  log_retention_days = var.log_retention_days
  tracing_mode       = var.enable_xray ? "Active" : "PassThrough"
}

module "api" {
  source               = "./modules/api"
  name                 = local.name
  lambda_invoke_arn    = module.api_fn.invoke_arn
  lambda_function_name = module.api_fn.function_name
  routes               = local.api_routes
  cors_allow_origins   = var.cors_allow_origins
  throttle_burst       = var.api_throttle_burst
  throttle_rate        = var.api_throttle_rate
  log_retention_days   = var.log_retention_days
}

module "frontend" {
  source      = "./modules/frontend"
  name        = local.name
  stage       = var.environment
  web_dir     = "${path.root}/../web"
  api_domain  = module.api.api_domain
  price_class = var.cloudfront_price_class
}

module "observability" {
  source             = "./modules/observability"
  name               = local.name
  alert_email        = var.alert_email
  monthly_budget_usd = var.monthly_budget_usd
  api_id             = module.api.api_id
  function_name      = module.api_fn.function_name
  table_name         = module.data.table_name
  nat_instance_id    = module.network.nat_instance_id
  nat_alarm          = var.nat_mode == "instance"
}
