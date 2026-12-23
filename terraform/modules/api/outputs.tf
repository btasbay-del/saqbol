output "api_id" {
  value = aws_apigatewayv2_api.this.id
}

output "api_endpoint" {
  value = aws_apigatewayv2_api.this.api_endpoint
}

output "api_domain" {
  description = "Host part of the endpoint (CloudFront origin)"
  value       = replace(aws_apigatewayv2_api.this.api_endpoint, "https://", "")
}
