variable "name" {
  type = string
}

variable "lambda_invoke_arn" {
  type = string
}

variable "lambda_function_name" {
  type = string
}

variable "routes" {
  type = list(string)
}

variable "cors_allow_origins" {
  description = "Browser origins allowed to call the API directly (the UI itself is same-origin via CloudFront)"
  type        = list(string)
  default     = ["http://localhost:8080"]
}

variable "throttle_burst" {
  type    = number
  default = 20
}

variable "throttle_rate" {
  type    = number
  default = 10
}

variable "log_retention_days" {
  type    = number
  default = 14
}
