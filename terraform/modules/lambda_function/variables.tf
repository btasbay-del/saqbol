variable "name" {
  type = string
}

variable "description" {
  type    = string
  default = ""
}

variable "zip_path" {
  description = "Path to a zip containing the Go binary named 'bootstrap'"
  type        = string
}

variable "memory_mb" {
  type    = number
  default = 256
}

variable "timeout_seconds" {
  type    = number
  default = 30
}

variable "reserved_concurrency" {
  description = "-1 = unreserved. New accounts (concurrency quota 10) cannot reserve any."
  type        = number
  default     = -1
}

variable "environment" {
  type    = map(string)
  default = {}
}

variable "policy_json" {
  description = "Inline IAM policy with exactly the permissions this function needs"
  type        = string
}

variable "subnet_ids" {
  type    = list(string)
  default = []
}

variable "security_group_ids" {
  type    = list(string)
  default = []
}

variable "log_retention_days" {
  type    = number
  default = 14
}

variable "tracing_mode" {
  type    = string
  default = "PassThrough"
  validation {
    condition     = contains(["PassThrough", "Active"], var.tracing_mode)
    error_message = "tracing_mode must be PassThrough or Active."
  }
}
