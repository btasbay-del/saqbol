variable "name" {
  type = string
}

variable "billing_mode" {
  description = "PROVISIONED (free tier) or PAY_PER_REQUEST"
  type        = string
  default     = "PROVISIONED"
  validation {
    condition     = contains(["PROVISIONED", "PAY_PER_REQUEST"], var.billing_mode)
    error_message = "billing_mode must be PROVISIONED or PAY_PER_REQUEST."
  }
}

variable "read_capacity" {
  type    = number
  default = 10
}

variable "write_capacity" {
  type    = number
  default = 10
}

variable "enable_pitr" {
  type    = bool
  default = false
}

variable "deletion_protection" {
  type    = bool
  default = false
}
