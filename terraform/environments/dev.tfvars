# Development: free tier (+ ~$7/month NAT instance on Free-plan credits).
environment        = "dev"
aws_region         = "eu-north-1"
nat_mode           = "instance" # t4g.nano NAT instance instead of a ~$32/month NAT Gateway
nat_instance_type  = "t3.micro"
gemini_model       = "gemini-3.1-flash-lite"
thinking_level     = "minimal"
llm_rpm            = 10
llm_rpd            = 400
log_retention_days = 7
enable_xray        = false
enable_pitr        = false
alert_email        = "" # set to receive alarms + a $5 budget alert
monthly_budget_usd = 5
