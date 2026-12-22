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

variable "grafana_db_endpoint" {
  description = "RDS endpoint in host:port format (for GF_DATABASE_HOST)"
  type        = string
}

variable "grafana_db_address" {
  description = "RDS hostname without port"
  type        = string
}

variable "grafana_db_port" {
  description = "RDS listening port"
  type        = number
}

variable "grafana_db_name" {
  description = "Grafana database name in RDS"
  type        = string
}

variable "grafana_db_username" {
  description = "Grafana database username in RDS"
  type        = string
}

variable "grafana_db_password" {
  description = "Grafana database password in RDS"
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
