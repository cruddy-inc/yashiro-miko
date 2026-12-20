output "yashiro_vpc_id" {
  value = aws_vpc.yashiro-vpc.id
}

output "yashiro_subnets_ids" {
  value = {
    public  = aws_subnet.yashiro-public-subnet[*].id
    private = aws_subnet.yashiro-private-subnet[*].id
  }
}

output "yashiro_security_group_ids" {
  value = {
    public-backend   = aws_security_group.yashiro-public-backend.id
    private-backend  = aws_security_group.yashiro-private-backend.id
    database         = aws_security_group.yashiro-database.id
    redis            = aws_security_group.yashiro-redis.id
    kafka            = aws_security_group.yashiro-kafka.id
    telemetry-bridge = aws_security_group.yashiro-telemetry-bridge.id
    telemetry        = aws_security_group.yashiro-telemetry.id
    telemetry-ui     = aws_security_group.yashiro-telemetry-ui.id
  }
}
