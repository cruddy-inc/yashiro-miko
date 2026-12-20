variable "vpc_cidr" {
  description = "CIDR block for the VPC"
  type        = string

  validation {
    condition     = can(regex("^([0-9]{1,3}\\.){3}[0-9]{1,3}/[0-9]{2}$", var.vpc_cidr))
    error_message = "Invalid VPC CIDR, follow the original CIDR syntax"
  }
}

variable "pub_subnet_cidr" {
  description = "Public CIDR block for the Subnet"
  type        = list(string)

  validation {
    condition = alltrue([
      for cidr in var.pub_subnet_cidr : can(regex("^([0-9]{1,3}\\.){3}[0-9]{1,3}/[0-9]{2}$", cidr))
    ])
    error_message = "Invalid Public Subnet CIDR, follow the original CIDR syntax"
  }
}

variable "priv_subnet_cidr" {
  description = "Private CIDR block for the Subnet"
  type        = list(string)

  validation {
    condition = alltrue([
      for cidr in var.priv_subnet_cidr : can(regex("^([0-9]{1,3}\\.){3}[0-9]{1,3}/[0-9]{2}$", cidr))
    ])
    error_message = "Invalid Private Subnet CIDR, follow the original CIDR syntax"
  }
}

variable "env" {
  description = "Deployment environment (staging/prod)"
  type        = string

  validation {
    condition     = contains(["staging", "prod"], var.env)
    error_message = "Invalid string, choose 'staging' or 'prod'"
  }
}
