// === INTERNET GATEWAY ===

resource "aws_internet_gateway" "yashiro-ig" {
  vpc_id = aws_vpc.yashiro-vpc.id

  tags = {
    Name = "yashiro-miko-${var.env}-ig"
  }
}

// === EIP/NAT ===

resource "aws_eip" "yashiro-eip" {
  domain = "vpc"

  tags = {
    Name = "yashiro-miko-${var.env}-eip"
  }

  depends_on = [aws_internet_gateway.yashiro-ig]
}

resource "aws_nat_gateway" "yashiro-nat" {
  count             = length(var.priv_subnet_cidr)
  connectivity_type = "private"

  allocation_id = aws_eip.yashiro-eip.id
  subnet_id     = aws_subnet.yashiro-private-subnet[count.index].id

  tags = {
    Name = "yashiro-miko-${var.env}-nat"
  }

  depends_on = [aws_internet_gateway.yashiro-ig]
}

// === PUBLIC ROUTE TABLE ===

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
  count          = length(var.pub_subnet_cidr)
  subnet_id      = aws_subnet.yashiro-public-subnet[count.index].id
  route_table_id = aws_route_table.yashiro-public-rt.id
}

// === PRIVATE ROUTE TABLE ===

resource "aws_route_table" "yashiro-private-rt" {
  count  = length(var.priv_subnet_cidr)
  vpc_id = aws_vpc.yashiro-vpc.id

  route {
    cidr_block = "0.0.0.0/0"
    gateway_id = aws_nat_gateway.yashiro-nat[count.index].id
  }

  tags = {
    Name = "yashiro-miko-${var.env}-private-rt"
  }
}

resource "aws_route_table_association" "yashiro-private-rt-association" {
  count          = length(var.priv_subnet_cidr)
  subnet_id      = aws_subnet.yashiro-private-subnet[count.index].id
  route_table_id = aws_route_table.yashiro-private-rt[count.index].id
}
