resource "aws_internet_gateway" "yashiro-ig" {
  vpc_id = aws_vpc.yashiro-vpc.id

  tags = {
    Name = "yashiro-miko-${var.env}-ig"
  }
}

resource "aws_route_table" "yashiro-public-rt" {
  vpc_id = aws_vpc.yashiro-vpc.id

  route {
    cidr_block = "0.0.0.0/0"
    gateway_id = aws_internet_gateway.yashiro-ig.id
  }

  tags = {
    Name = "yashiro-miko-${var.env}-public-rt"
  }

}

resource "aws_route_table_association" "yashiro-public-rt-association" {
  for_each       = toset(var.pub_subnet_cidr)
  subnet_id      = each.value.id
  route_table_id = aws_route_table.yashiro-public-rt.id
}
