variable "vpc" {
  description = "VPC ID for the ECS cluster"
  type        = string
}

variable "subnet" {
  description = "Subnet IDs for ECS cluster"
  type        = map(list(string))
}

variable "security_group" {
  description = "Security group ID for ECS cluster"
  type        = map(string)
}

variable "services" {
  description = "yashiro-miko's existing services"
  type        = list(string)
}

variable "env" {
  description = "Deployment environment (staging/prod)"
  type        = string

  validation {
    condition     = contains(["staging", "prod"], var.env)
    error_message = "Invalid string, choose 'staging' or 'prod'"
  }
}
