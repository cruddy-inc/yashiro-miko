// FIND DOCUMENTATION:
// https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/vpc#example-usage
// https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/vpc#argument-reference
resource "aws_vpc" "yashiro-vpc" {
  cidr_block           = var.vpc_cidr
  enable_dns_support   = true
  enable_dns_hostnames = true
  tags = {
    Name = "yashiro-miko-${var.env}-vpc"
  }
}

data "aws_availability_zones" "yashiro-az" {
  state = "available"
}

// FIND DOCUMENTATION: https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/subnet.html#basic-usage
resource "aws_subnet" "yashiro-public-subnet" {
  count  = length(var.pub_subnet_cidr)
  vpc_id = aws_vpc.yashiro-vpc.id

  cidr_block           = var.pub_subnet_cidr[count.index]
  availability_zone_id = data.aws_availability_zones.yashiro-az.names[count.index]

  tags = {
    Name = "yashiro-miko-public-${var.env}-${count.index}-subnet"
  }
}

resource "aws_subnet" "yashiro-private-subnet" {
  count  = length(var.priv_subnet_cidr)
  vpc_id = aws_vpc.yashiro-vpc.id

  cidr_block           = var.priv_subnet_cidr[count.index]
  availability_zone_id = data.aws_availability_zones.yashiro-az.names[count.index]

  tags = {
    Name = "yashiro-miko-private-${var.env}-${count.index}-subnet"
  }
}
