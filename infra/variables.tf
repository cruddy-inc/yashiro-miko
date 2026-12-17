variable "env" {
  description = "Deployment environment (staging/prod)"
  type        = string

  validation {
    condition     = contains(["staging", "prod"], var.env)
    error_message = "Invalid string, choose 'staging' or 'prod'"
  }
}

variable "instance_type" {
  description = "Instance type"
  type        = string

  validation {
    condition     = can(regex("^[a-z]{1,3}([1-9][0-9]*[a-z0-9]*|-[a-z0-9]+)(-[a-z0-9]+)*\\.(nano|micro|small|medium|large|([2-9]|[1-9][0-9]+)?xlarge|metal(-[1-9][0-9]*xl)?)$"), var.instance_type)
    error_message = "Invalid instance type, please follow AWS docs"
  }
}

variable "db_deletion_protection" {
  description = "Prevent accidental deletion of the RDS instance"
  type        = bool
}
