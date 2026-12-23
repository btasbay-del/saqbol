# Secrets live in SSM Parameter Store (SecureString, standard tier = free).
#
# The Gemini key is created with a placeholder and Terraform ignores later
# changes, so the real key is set out-of-band (scripts/set-secrets.sh) and is
# never written to Terraform state, tfvars or Lambda environment variables.

resource "aws_ssm_parameter" "gemini_api_key" {
  name        = "/${var.name}/gemini-api-key"
  description = "Gemini API key (set with scripts/set-secrets.sh)"
  type        = "SecureString"
  value       = "CHANGE_ME"

  lifecycle {
    ignore_changes = [value]
  }
}

data "aws_kms_alias" "ssm" {
  name = "alias/aws/ssm"
}

# Shared secret for the Telegram webhook. Telegram sends it in the
# X-Telegram-Bot-Api-Secret-Token header; requests without it get 401, so
# nobody else can push fake updates. The bot TOKEN itself is never stored in
# AWS: it is only used once, locally, by scripts/telegram-webhook.sh.
resource "random_password" "telegram_webhook" {
  length  = 48
  special = false # Telegram allows only A-Z, a-z, 0-9, _ and -
}

resource "aws_ssm_parameter" "telegram_webhook_secret" {
  name        = "/${var.name}/telegram-webhook-secret"
  description = "Secret token Telegram sends with every webhook call"
  type        = "SecureString"
  value       = random_password.telegram_webhook.result
}

# Pepper for phone-number hashes (package phone). Reported numbers and the
# reporters' IPs are stored only as HMAC-SHA256 with this secret, so the
# table cannot be turned back into a list of phone numbers.
resource "random_password" "phone_pepper" {
  length  = 48
  special = false
}

resource "aws_ssm_parameter" "phone_pepper" {
  name        = "/${var.name}/phone-pepper"
  description = "Secret used to hash phone numbers and reporter IPs"
  type        = "SecureString"
  value       = random_password.phone_pepper.result
}
