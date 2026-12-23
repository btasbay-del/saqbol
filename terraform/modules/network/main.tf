# Networking: VPC with one public subnet (NAT) and two private subnets (Lambda).
#
# Cost decision: a managed NAT Gateway costs ~$32/month + data — far outside
# the free tier. nat_mode = "instance" runs a tiny NAT instance instead
# (t3.micro ≈ $12/month on credits incl. IPv4; 750 h/month free on legacy
# 12-month free-tier accounts). nat_mode = "gateway" is the production
# option; "none" keeps Lambda outside the VPC (cheapest, least isolated).
#
# DynamoDB and S3 traffic never touches the NAT: free gateway endpoints route
# it privately inside AWS.

locals {
  in_vpc       = var.nat_mode != "none"
  use_instance = var.nat_mode == "instance"
  use_gateway  = var.nat_mode == "gateway"
  azs          = slice(data.aws_availability_zones.this.names, 0, 2)
  # Graviton types (t4g.*) need the arm64 AMI.
  nat_arch = startswith(var.nat_instance_type, "t4g") || startswith(var.nat_instance_type, "c7g") ? "arm64" : "x86_64"
}

data "aws_availability_zones" "this" {
  state = "available"
}

data "aws_region" "current" {}

resource "aws_vpc" "this" {
  count                = local.in_vpc ? 1 : 0
  cidr_block           = var.cidr_block
  enable_dns_support   = true
  enable_dns_hostnames = true
  tags                 = { Name = "${var.name}-vpc" }
}

resource "aws_internet_gateway" "this" {
  count  = local.in_vpc ? 1 : 0
  vpc_id = aws_vpc.this[0].id
  tags   = { Name = "${var.name}-igw" }
}

resource "aws_subnet" "public" {
  count             = local.in_vpc ? 1 : 0
  vpc_id            = aws_vpc.this[0].id
  cidr_block        = cidrsubnet(var.cidr_block, 8, 0)
  availability_zone = local.azs[0]
  tags              = { Name = "${var.name}-public-a", Tier = "public" }
}

resource "aws_subnet" "private" {
  count             = local.in_vpc ? 2 : 0
  vpc_id            = aws_vpc.this[0].id
  cidr_block        = cidrsubnet(var.cidr_block, 8, 10 + count.index)
  availability_zone = local.azs[count.index]
  tags              = { Name = "${var.name}-private-${count.index}", Tier = "private" }
}

resource "aws_route_table" "public" {
  count  = local.in_vpc ? 1 : 0
  vpc_id = aws_vpc.this[0].id
  route {
    cidr_block = "0.0.0.0/0"
    gateway_id = aws_internet_gateway.this[0].id
  }
  tags = { Name = "${var.name}-public-rt" }
}

resource "aws_route_table_association" "public" {
  count          = local.in_vpc ? 1 : 0
  subnet_id      = aws_subnet.public[0].id
  route_table_id = aws_route_table.public[0].id
}

resource "aws_route_table" "private" {
  count  = local.in_vpc ? 1 : 0
  vpc_id = aws_vpc.this[0].id
  tags   = { Name = "${var.name}-private-rt" }
}

resource "aws_route_table_association" "private" {
  count          = local.in_vpc ? 2 : 0
  subnet_id      = aws_subnet.private[count.index].id
  route_table_id = aws_route_table.private[0].id
}

# ---------- NAT instance (free-tier) ----------

data "aws_ssm_parameter" "al2023" {
  count = local.use_instance ? 1 : 0
  name  = "/aws/service/ami-amazon-linux-latest/al2023-ami-kernel-default-${local.nat_arch}"
}

resource "aws_security_group" "nat" {
  count       = local.use_instance ? 1 : 0
  name        = "${var.name}-nat"
  description = "NAT instance: forward traffic from private subnets"
  vpc_id      = aws_vpc.this[0].id

  ingress {
    description = "All traffic from inside the VPC (to be NATed)"
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = [var.cidr_block]
  }
  egress {
    description = "Internet"
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
  }
  tags = { Name = "${var.name}-nat-sg" }
}

resource "aws_instance" "nat" {
  count                       = local.use_instance ? 1 : 0
  ami                         = data.aws_ssm_parameter.al2023[0].value
  instance_type               = var.nat_instance_type
  subnet_id                   = aws_subnet.public[0].id
  vpc_security_group_ids      = [aws_security_group.nat[0].id]
  associate_public_ip_address = true
  source_dest_check           = false # required for a NAT

  metadata_options {
    http_tokens   = "required" # IMDSv2 only
    http_endpoint = "enabled"
  }
  root_block_device {
    volume_type = "gp3"
    volume_size = 8
    encrypted   = true
  }
  user_data = templatefile("${path.module}/nat-userdata.sh", { vpc_cidr = var.cidr_block })

  # AMI updates must not silently replace the NAT (and cut egress).
  lifecycle {
    ignore_changes = [ami, user_data]
  }
  tags = { Name = "${var.name}-nat" }
}

resource "aws_route" "private_nat_instance" {
  count                  = local.use_instance ? 1 : 0
  route_table_id         = aws_route_table.private[0].id
  destination_cidr_block = "0.0.0.0/0"
  network_interface_id   = aws_instance.nat[0].primary_network_interface_id
}

# ---------- managed NAT gateway (production option, not free) ----------

resource "aws_eip" "nat" {
  count  = local.use_gateway ? 1 : 0
  domain = "vpc"
  tags   = { Name = "${var.name}-nat-eip" }
}

resource "aws_nat_gateway" "this" {
  count         = local.use_gateway ? 1 : 0
  allocation_id = aws_eip.nat[0].id
  subnet_id     = aws_subnet.public[0].id
  tags          = { Name = "${var.name}-natgw" }
  depends_on    = [aws_internet_gateway.this]
}

resource "aws_route" "private_nat_gateway" {
  count                  = local.use_gateway ? 1 : 0
  route_table_id         = aws_route_table.private[0].id
  destination_cidr_block = "0.0.0.0/0"
  nat_gateway_id         = aws_nat_gateway.this[0].id
}

# ---------- free gateway endpoints ----------

resource "aws_vpc_endpoint" "s3" {
  count             = local.in_vpc ? 1 : 0
  vpc_id            = aws_vpc.this[0].id
  service_name      = "com.amazonaws.${data.aws_region.current.region}.s3"
  vpc_endpoint_type = "Gateway"
  route_table_ids   = [aws_route_table.private[0].id]
  tags              = { Name = "${var.name}-s3-endpoint" }
}

resource "aws_vpc_endpoint" "dynamodb" {
  count             = local.in_vpc ? 1 : 0
  vpc_id            = aws_vpc.this[0].id
  service_name      = "com.amazonaws.${data.aws_region.current.region}.dynamodb"
  vpc_endpoint_type = "Gateway"
  route_table_ids   = [aws_route_table.private[0].id]
  tags              = { Name = "${var.name}-dynamodb-endpoint" }
}

# ---------- Lambda security group ----------

resource "aws_security_group" "lambda" {
  count       = local.in_vpc ? 1 : 0
  name        = "${var.name}-lambda"
  description = "Lambda functions: no inbound, HTTPS outbound only"
  vpc_id      = aws_vpc.this[0].id

  egress {
    description = "HTTPS to AWS APIs and the Gemini API"
    from_port   = 443
    to_port     = 443
    protocol    = "tcp"
    cidr_blocks = ["0.0.0.0/0"]
  }
  tags = { Name = "${var.name}-lambda-sg" }
}

# ---------- optional VPC flow logs (rejected traffic only, to limit cost) ----------

resource "aws_cloudwatch_log_group" "flow" {
  count             = local.in_vpc && var.enable_flow_logs ? 1 : 0
  name              = "/vpc/${var.name}/flow-logs"
  retention_in_days = var.log_retention_days
}

data "aws_iam_policy_document" "flow_assume" {
  statement {
    actions = ["sts:AssumeRole"]
    principals {
      type        = "Service"
      identifiers = ["vpc-flow-logs.amazonaws.com"]
    }
  }
}

resource "aws_iam_role" "flow" {
  count              = local.in_vpc && var.enable_flow_logs ? 1 : 0
  name               = "${var.name}-flow-logs"
  assume_role_policy = data.aws_iam_policy_document.flow_assume.json
}

resource "aws_iam_role_policy" "flow" {
  count = local.in_vpc && var.enable_flow_logs ? 1 : 0
  role  = aws_iam_role.flow[0].id
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect   = "Allow"
      Action   = ["logs:CreateLogStream", "logs:PutLogEvents", "logs:DescribeLogStreams"]
      Resource = "${aws_cloudwatch_log_group.flow[0].arn}:*"
    }]
  })
}

resource "aws_flow_log" "this" {
  count           = local.in_vpc && var.enable_flow_logs ? 1 : 0
  vpc_id          = aws_vpc.this[0].id
  traffic_type    = "REJECT"
  log_destination = aws_cloudwatch_log_group.flow[0].arn
  iam_role_arn    = aws_iam_role.flow[0].arn
}
