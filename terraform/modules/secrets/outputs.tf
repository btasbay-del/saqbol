output "gemini_key_param_name" {
  value = aws_ssm_parameter.gemini_api_key.name
}

output "gemini_key_param_arn" {
  value = aws_ssm_parameter.gemini_api_key.arn
}

output "ssm_kms_key_arn" {
  value = data.aws_kms_alias.ssm.target_key_arn
}

output "telegram_secret_param_name" {
  value = aws_ssm_parameter.telegram_webhook_secret.name
}

output "telegram_secret_param_arn" {
  value = aws_ssm_parameter.telegram_webhook_secret.arn
}

output "phone_pepper_param_name" {
  value = aws_ssm_parameter.phone_pepper.name
}

output "phone_pepper_param_arn" {
  value = aws_ssm_parameter.phone_pepper.arn
}
