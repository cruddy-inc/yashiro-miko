variable "region" {
  description = "Region where the resources will be created"
  type        = string
}

variable "env" {
  description = "Deployment environment (staging/prod)"
  type        = string

  validation {
    condition     = contains(["staging", "prod"], var.env)
    error_message = "Invalid string, choose 'staging' or 'prod'"
  }
}
