resource "aws_elasticache_serverless_cache" "yashiro-redis" {
  engine = "redis"
  name   = "yashiro-${var.env}-redis"
  cache_usage_limits {
    data_storage {
      maximum = var.env == "prod" ? 30 : 5
      unit    = "GB"
    }
    ecpu_per_second {
      maximum = var.env == "prod" ? 15000 : 2500
    }
  }
  description        = "yashiro-miko's ${var.env} redis server"
  security_group_ids = [var.security_group["redis"]]
  subnet_ids         = var.subnet["private"]
}
