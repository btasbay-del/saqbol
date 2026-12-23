variable "name" {
  description = "Name prefix for all resources"
  type        = string
}

variable "cidr_block" {
  description = "VPC CIDR"
  type        = string
  default     = "10.20.0.0/16"
}

variable "nat_mode" {
  description = "instance (free-tier NAT EC2), gateway (managed, paid) or none (Lambda outside VPC)"
  type        = string
  default     = "instance"
  validation {
    condition     = contains(["instance", "gateway", "none"], var.nat_mode)
    error_message = "nat_mode must be instance, gateway or none."
  }
}

variable "nat_instance_type" {
  description = "t4g.nano (cheapest, Graviton) or t3.micro (750 h free on legacy free-tier accounts)"
  type        = string
  default     = "t4g.nano"
}

variable "enable_flow_logs" {
  type    = bool
  default = false
}

variable "log_retention_days" {
  type    = number
  default = 14
}
