variable "name" {
  type = string
}

variable "alert_email" {
  description = "Email for alarms and budget alerts (empty = no subscription, no budget)"
  type        = string
  default     = ""
}

variable "monthly_budget_usd" {
  type    = number
  default = 5
}

variable "api_id" {
  type = string
}

variable "function_name" {
  type = string
}

variable "table_name" {
  type = string
}

variable "nat_instance_id" {
  type    = string
  default = null
}

variable "nat_alarm" {
  type    = bool
  default = false
}
