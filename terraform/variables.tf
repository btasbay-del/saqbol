# ---------- environment ----------

variable "project" {
  type    = string
  default = "saqbol"
}

variable "environment" {
  description = "dev | prod"
  type        = string
  validation {
    condition     = contains(["dev", "prod"], var.environment)
    error_message = "environment must be dev or prod."
  }
}

variable "aws_region" {
  type    = string
  default = "eu-north-1"
}

variable "build_dir" {
  description = "Where `make build` puts api.zip"
  type        = string
  default     = "../build"
}

# ---------- AI model ----------

variable "gemini_model" {
  description = "Gemini model id — copy the exact current id from AI Studio"
  type        = string
  default     = "gemini-3.1-flash-lite"
}

variable "thinking_level" {
  description = "Gemini 3.x thinking level (minimal = fast and cheap). Empty = not sent."
  type        = string
  default     = "minimal"
}

variable "thinking_budget" {
  description = "Gemini 2.5 thinking budget (0 = off). -1 = not sent."
  type        = number
  default     = -1
}

variable "llm_rpm" {
  description = "Gemini requests/minute for the whole deployment (keep below your AI Studio RPM)"
  type        = number
  default     = 10
}

variable "llm_rpd" {
  description = "Gemini requests/day — free-tier guard; above it checks run in rules-only mode"
  type        = number
  default     = 400
}

variable "ai_wait_seconds" {
  description = "Max seconds a request waits for a rate-limit slot / Gemini before falling back to rules"
  type        = number
  default     = 15
}

# ---------- API ----------

variable "api_throttle_burst" {
  type    = number
  default = 20
}

variable "api_throttle_rate" {
  type    = number
  default = 5
}

variable "cors_allow_origins" {
  description = "Extra origins for direct API calls (the CloudFront UI is same-origin)"
  type        = list(string)
  default     = ["http://localhost:8080"]
}

# ---------- network ----------

variable "vpc_cidr" {
  type    = string
  default = "10.20.0.0/16"
}

variable "nat_mode" {
  description = "instance (cheap NAT EC2) | gateway (managed, ~$32/month) | none (Lambda outside VPC)"
  type        = string
  default     = "instance"
}

variable "nat_instance_type" {
  description = "t3.micro (free-tier eligible; ~$12/month incl. IPv4 on Free-plan credits, free on legacy tier)"
  type        = string
  default     = "t3.micro"
}

variable "enable_flow_logs" {
  type    = bool
  default = false
}

# ---------- data ----------

variable "dynamodb_billing_mode" {
  type    = string
  default = "PROVISIONED"
}

variable "dynamodb_rcu" {
  type    = number
  default = 10
}

variable "dynamodb_wcu" {
  type    = number
  default = 10
}

variable "enable_pitr" {
  type    = bool
  default = false
}

# ---------- edge / ops ----------

variable "cloudfront_price_class" {
  type    = string
  default = "PriceClass_100"
}

variable "log_retention_days" {
  type    = number
  default = 14
}

variable "enable_xray" {
  type    = bool
  default = false
}

variable "alert_email" {
  description = "Email for alarms and budget alerts (confirm the SNS subscription e-mail)"
  type        = string
  default     = ""
}

variable "monthly_budget_usd" {
  type    = number
  default = 5
}
