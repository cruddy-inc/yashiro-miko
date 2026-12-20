variable "security_group" {
  description = "Security Group for non-ECS instances"
  type        = map(string)
}

variable "subnet" {
  description = "Subnet IDs for ECS cluster"
  type        = map(list(string))
}

variable "env" {
  description = "Deployment environment (staging/prod)"
  type        = string

  validation {
    condition     = contains(["staging", "prod"], var.env)
    error_message = "Invalid string, choose 'staging' or 'prod'"
  }
}
