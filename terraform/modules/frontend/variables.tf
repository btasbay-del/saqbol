variable "name" {
  type = string
}

variable "stage" {
  type = string
}

variable "web_dir" {
  description = "Directory with the static site (index.html, app.js, styles.css)"
  type        = string
}

variable "api_domain" {
  description = "Execute-api host name of the HTTP API (no scheme)"
  type        = string
}

variable "price_class" {
  description = "PriceClass_100 = NA+EU edges only (cheapest)"
  type        = string
  default     = "PriceClass_100"
}
