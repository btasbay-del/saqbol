# Production-like profile: same architecture, stronger durability/observability.
environment        = "prod"
aws_region         = "eu-north-1"
nat_mode           = "instance" # "gateway" for a managed, highly available NAT (~$32/month + data)
gemini_model       = "gemini-3.1-flash-lite"
thinking_level     = "minimal"
llm_rpm            = 10
llm_rpd            = 450
log_retention_days = 30
enable_xray        = true # 100k traces/month free
enable_pitr        = true # DynamoDB point-in-time recovery
enable_flow_logs   = true # REJECT-only VPC flow logs
alert_email        = ""
monthly_budget_usd = 10
