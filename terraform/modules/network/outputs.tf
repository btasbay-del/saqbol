output "enabled" {
  description = "Whether Lambda runs inside the VPC"
  value       = local.in_vpc
}

output "vpc_id" {
  value = local.in_vpc ? aws_vpc.this[0].id : null
}

output "private_subnet_ids" {
  value = aws_subnet.private[*].id
}

output "lambda_security_group_ids" {
  value = aws_security_group.lambda[*].id
}

output "nat_instance_id" {
  value = local.use_instance ? aws_instance.nat[0].id : null
}
