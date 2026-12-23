output "app_url" {
  description = "Public URL (UI + API under /v1)"
  value       = module.frontend.url
}

output "api_endpoint" {
  description = "Direct API Gateway endpoint (bypasses CloudFront)"
  value       = module.api.api_endpoint
}

output "cloudfront_distribution_id" {
  value = module.frontend.distribution_id
}

output "table_name" {
  value = module.data.table_name
}

output "function_name" {
  value = module.api_fn.function_name
}

output "gemini_key_param" {
  description = "Set the real key with scripts/set-secrets.sh"
  value       = module.secrets.gemini_key_param_name
}

output "dashboard_url" {
  value = module.observability.dashboard_url
}

output "nat_instance_id" {
  value = module.network.nat_instance_id
}

output "telegram_webhook_url" {
  description = "Register with scripts/telegram-webhook.sh"
  value       = "${module.api.api_endpoint}/v1/telegram"
}

output "telegram_secret_param" {
  value = module.secrets.telegram_secret_param_name
}
