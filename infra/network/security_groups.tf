// FIND DOCUMENTATION: https://registry.terraform.io/providers/hashicorp/aws/5.7.0/docs/resources/security_group?lang=typescript

// === SECURITY GROUPS ===

resource "aws_security_group" "yashiro-public-backend" {
  name        = "yashiro-miko-public-backend-${var.env}-sg"
  description = "public security group for yashiro-miko backend"
  vpc_id      = aws_vpc.yashiro-vpc.id
}

resource "aws_security_group" "yashiro-private-backend" {
  name        = "yashiro-miko-private-backend-${var.env}-sg"
  description = "private security group for yashiro-miko backend"
  vpc_id      = aws_vpc.yashiro-vpc.id
}

resource "aws_security_group" "yashiro-database" {
  name        = "yashiro-miko-database-${var.env}-sg"
  description = "security group for yashiro-miko postgres database"
  vpc_id      = aws_vpc.yashiro-vpc.id
}

resource "aws_security_group" "yashiro-redis" {
  name        = "yashiro-miko-redis-${var.env}-sg"
  description = "security group for yashiro-miko redis"
  vpc_id      = aws_vpc.yashiro-vpc.id
}

resource "aws_security_group" "yashiro-kafka" {
  name        = "yashiro-miko-kafka-${var.env}-sg"
  description = "security group for yashiro-miko kafka (msk)"
  vpc_id      = aws_vpc.yashiro-vpc.id
}

resource "aws_security_group" "yashiro-telemetry-bridge" {
  name        = "yashiro-miko-telemetry-bridge-${var.env}-sg"
  description = "security group for yashiro-miko otel collector"
  vpc_id      = aws_vpc.yashiro-vpc.id
}

resource "aws_security_group" "yashiro-telemetry" {
  name        = "yashiro-miko-telemetry-${var.env}-sg"
  description = "security group for yashiro-miko loki and tempo"
  vpc_id      = aws_vpc.yashiro-vpc.id
}

resource "aws_security_group" "yashiro-telemetry-ui" {
  name        = "yashiro-miko-telemetry-ui-${var.env}-sg"
  description = "security group for yashiro-miko grafana"
  vpc_id      = aws_vpc.yashiro-vpc.id
}

// === INGRESS/EGRESS BACKEND PUBLIC (yaotose) ===

resource "aws_vpc_security_group_egress_rule" "public_backend_egress_https" {
  security_group_id = aws_security_group.yashiro-public-backend.id
  // Allow us to interact with whatever https domain
  cidr_ipv4   = "0.0.0.0/0"
  ip_protocol = "tcp"
  from_port   = 443
  to_port     = 443
  description = "allow outbound https from public backend"
}

resource "aws_vpc_security_group_ingress_rule" "public_backend_ingress_http_service" {
  security_group_id            = aws_security_group.yashiro-public-backend.id
  referenced_security_group_id = aws_security_group.yashiro-private-backend.id
  ip_protocol                  = "tcp"
  from_port                    = 8080
  to_port                      = 8080
  description                  = "allow yaotose to accept http from oumi"
}

resource "aws_vpc_security_group_egress_rule" "public_backend_egress_database" {
  security_group_id            = aws_security_group.yashiro-public-backend.id
  referenced_security_group_id = aws_security_group.yashiro-database.id
  ip_protocol                  = "tcp"
  from_port                    = 5432
  to_port                      = 5432
  description                  = "allow public backend to connect to postgres"
}

resource "aws_vpc_security_group_egress_rule" "public_backend_egress_redis" {
  security_group_id            = aws_security_group.yashiro-public-backend.id
  referenced_security_group_id = aws_security_group.yashiro-redis.id
  ip_protocol                  = "tcp"
  from_port                    = 6379
  to_port                      = 6379
  description                  = "allow public backend to connect to redis"
}

resource "aws_vpc_security_group_egress_rule" "public_backend_egress_kafka" {
  security_group_id            = aws_security_group.yashiro-public-backend.id
  referenced_security_group_id = aws_security_group.yashiro-kafka.id
  ip_protocol                  = "tcp"
  from_port                    = 9098
  to_port                      = 9098
  description                  = "allow public backend to connect to kafka (iam)"
}

resource "aws_vpc_security_group_egress_rule" "public_backend_egress_otlp" {
  security_group_id            = aws_security_group.yashiro-public-backend.id
  referenced_security_group_id = aws_security_group.yashiro-telemetry-bridge.id
  ip_protocol                  = "tcp"
  from_port                    = 4317
  to_port                      = 4318
  description                  = "allow public backend to send telemetry to otel collector"
}

// === INGRESS/EGRESS BACKEND PRIVATE (oumi, azami, miko, tsubaki) ===

resource "aws_vpc_security_group_egress_rule" "private_backend_egress_https" {
  security_group_id = aws_security_group.yashiro-private-backend.id
  cidr_ipv4         = "0.0.0.0/0"
  ip_protocol       = "tcp"
  from_port         = 443
  to_port           = 443
  description       = "allow outbound https from private backend"
}

resource "aws_vpc_security_group_egress_rule" "private_backend_egress_http_public_service" {
  security_group_id            = aws_security_group.yashiro-private-backend.id
  referenced_security_group_id = aws_security_group.yashiro-public-backend.id
  ip_protocol                  = "tcp"
  from_port                    = 8080
  to_port                      = 8080
  description                  = "allow oumi to call yaotose (http)"
}

resource "aws_vpc_security_group_egress_rule" "private_backend_egress_http_service" {
  security_group_id            = aws_security_group.yashiro-private-backend.id
  referenced_security_group_id = aws_security_group.yashiro-private-backend.id
  ip_protocol                  = "tcp"
  from_port                    = 8081
  to_port                      = 8081
  description                  = "allow oumi to call azami (http)"
}

resource "aws_vpc_security_group_egress_rule" "private_backend_egress_grpc_service" {
  security_group_id            = aws_security_group.yashiro-private-backend.id
  referenced_security_group_id = aws_security_group.yashiro-private-backend.id
  ip_protocol                  = "tcp"
  from_port                    = 50051
  to_port                      = 50051
  description                  = "allow miko to call tsubaki (grpc)"
}

resource "aws_vpc_security_group_egress_rule" "private_backend_egress_database" {
  security_group_id            = aws_security_group.yashiro-private-backend.id
  referenced_security_group_id = aws_security_group.yashiro-database.id
  ip_protocol                  = "tcp"
  from_port                    = 5432
  to_port                      = 5432
  description                  = "allow private backend to connect to postgres"
}

resource "aws_vpc_security_group_egress_rule" "private_backend_egress_redis" {
  security_group_id            = aws_security_group.yashiro-private-backend.id
  referenced_security_group_id = aws_security_group.yashiro-redis.id
  ip_protocol                  = "tcp"
  from_port                    = 6379
  to_port                      = 6379
  description                  = "allow private backend to connect to redis"
}

resource "aws_vpc_security_group_egress_rule" "private_backend_egress_kafka" {
  security_group_id            = aws_security_group.yashiro-private-backend.id
  referenced_security_group_id = aws_security_group.yashiro-kafka.id
  ip_protocol                  = "tcp"
  from_port                    = 9098
  to_port                      = 9098
  description                  = "allow private backend to connect to kafka (iam)"
}

resource "aws_vpc_security_group_egress_rule" "private_backend_egress_otlp" {
  security_group_id            = aws_security_group.yashiro-private-backend.id
  referenced_security_group_id = aws_security_group.yashiro-telemetry-bridge.id
  ip_protocol                  = "tcp"
  from_port                    = 4317
  to_port                      = 4318
  description                  = "allow private backend to send telemetry to otel collector"
}

resource "aws_vpc_security_group_ingress_rule" "private_backend_ingress_http_service" {
  security_group_id            = aws_security_group.yashiro-private-backend.id
  referenced_security_group_id = aws_security_group.yashiro-private-backend.id
  ip_protocol                  = "tcp"
  from_port                    = 8081
  to_port                      = 8081
  description                  = "allow azami to accept http from oumi"
}

resource "aws_vpc_security_group_ingress_rule" "private_backend_ingress_grpc_service" {
  security_group_id            = aws_security_group.yashiro-private-backend.id
  referenced_security_group_id = aws_security_group.yashiro-private-backend.id
  ip_protocol                  = "tcp"
  from_port                    = 50051
  to_port                      = 50051
  description                  = "allow tsubaki to accept grpc from miko"
}

// === INGRESS/EGRESS DATABASE ===

resource "aws_vpc_security_group_ingress_rule" "database_ingress_public_backend" {
  security_group_id            = aws_security_group.yashiro-database.id
  referenced_security_group_id = aws_security_group.yashiro-public-backend.id
  ip_protocol                  = "tcp"
  from_port                    = 5432
  to_port                      = 5432
  description                  = "allow postgres traffic from public backend"
}

resource "aws_vpc_security_group_ingress_rule" "database_ingress_private_backend" {
  security_group_id            = aws_security_group.yashiro-database.id
  referenced_security_group_id = aws_security_group.yashiro-private-backend.id
  ip_protocol                  = "tcp"
  from_port                    = 5432
  to_port                      = 5432
  description                  = "allow postgres traffic from private backend"
}

// === INGRESS/EGRESS REDIS ===

resource "aws_vpc_security_group_ingress_rule" "redis_ingress_public_backend" {
  security_group_id            = aws_security_group.yashiro-redis.id
  referenced_security_group_id = aws_security_group.yashiro-public-backend.id
  ip_protocol                  = "tcp"
  from_port                    = 6379
  to_port                      = 6379
  description                  = "allow redis traffic from public backend"
}

resource "aws_vpc_security_group_ingress_rule" "redis_ingress_private_backend" {
  security_group_id            = aws_security_group.yashiro-redis.id
  referenced_security_group_id = aws_security_group.yashiro-private-backend.id
  ip_protocol                  = "tcp"
  from_port                    = 6379
  to_port                      = 6379
  description                  = "allow redis traffic from private backend"
}

// === INGRESS/EGRESS KAFKA (MSK) ===

resource "aws_vpc_security_group_ingress_rule" "kafka_ingress_public_backend" {
  security_group_id            = aws_security_group.yashiro-kafka.id
  referenced_security_group_id = aws_security_group.yashiro-public-backend.id
  ip_protocol                  = "tcp"
  from_port                    = 9098
  to_port                      = 9098
  description                  = "allow kafka traffic from public backend"
}

resource "aws_vpc_security_group_ingress_rule" "kafka_ingress_private_backend" {
  security_group_id            = aws_security_group.yashiro-kafka.id
  referenced_security_group_id = aws_security_group.yashiro-private-backend.id
  ip_protocol                  = "tcp"
  from_port                    = 9098
  to_port                      = 9098
  description                  = "allow kafka traffic from private backend"
}

// === INGRESS/EGRESS TELEMETRY BRIDGE (OTel) ===

resource "aws_vpc_security_group_ingress_rule" "telemetry_bridge_ingress_public_backend" {
  security_group_id            = aws_security_group.yashiro-telemetry-bridge.id
  referenced_security_group_id = aws_security_group.yashiro-public-backend.id
  ip_protocol                  = "tcp"
  from_port                    = 4318
  to_port                      = 4318
  description                  = "allow otlp traffic from public backend"
}

resource "aws_vpc_security_group_ingress_rule" "telemetry_bridge_ingress_private_backend" {
  security_group_id            = aws_security_group.yashiro-telemetry-bridge.id
  referenced_security_group_id = aws_security_group.yashiro-private-backend.id
  ip_protocol                  = "tcp"
  from_port                    = 4318
  to_port                      = 4318
  description                  = "allow otlp traffic from private backend"
}

resource "aws_vpc_security_group_egress_rule" "telemetry_bridge_loki_egress" {
  security_group_id            = aws_security_group.yashiro-telemetry-bridge.id
  referenced_security_group_id = aws_security_group.yashiro-telemetry.id
  ip_protocol                  = "tcp"
  from_port                    = 3100
  to_port                      = 3100
  description                  = "allow otel collector to push logs to loki"
}

resource "aws_vpc_security_group_egress_rule" "telemetry_bridge_tempo_egress" {
  security_group_id            = aws_security_group.yashiro-telemetry-bridge.id
  referenced_security_group_id = aws_security_group.yashiro-telemetry.id
  ip_protocol                  = "tcp"
  from_port                    = 4318
  to_port                      = 4318
  description                  = "allow otel collector to push traces to tempo"
}

resource "aws_vpc_security_group_egress_rule" "telemetry_bridge_prometheus_egress" {
  security_group_id            = aws_security_group.yashiro-telemetry-bridge.id
  referenced_security_group_id = aws_security_group.yashiro-telemetry.id
  ip_protocol                  = "tcp"
  from_port                    = 9090
  to_port                      = 9090
  description                  = "allow otel collector to push metrics to prometheus"
}

// === INGRESS/EGRESS TELEMETRY (Loki & Tempo & Prometheus) ===

resource "aws_vpc_security_group_ingress_rule" "telemetry_loki_from_otel_ingress" {
  security_group_id            = aws_security_group.yashiro-telemetry.id
  referenced_security_group_id = aws_security_group.yashiro-telemetry-bridge.id
  ip_protocol                  = "tcp"
  from_port                    = 3100
  to_port                      = 3100
  description                  = "allow loki to receive logs from otel collector"
}

resource "aws_vpc_security_group_ingress_rule" "telemetry_loki_from_grafana_ingress" {
  security_group_id            = aws_security_group.yashiro-telemetry.id
  referenced_security_group_id = aws_security_group.yashiro-telemetry-ui.id
  ip_protocol                  = "tcp"
  from_port                    = 3100
  to_port                      = 3100
  description                  = "allow loki to accept queries from grafana"
}

resource "aws_vpc_security_group_ingress_rule" "telemetry_tempo_from_otel_ingress" {
  security_group_id            = aws_security_group.yashiro-telemetry.id
  referenced_security_group_id = aws_security_group.yashiro-telemetry-bridge.id
  ip_protocol                  = "tcp"
  from_port                    = 4318
  to_port                      = 4318
  description                  = "allow tempo to receive traces from otel collector"
}

resource "aws_vpc_security_group_ingress_rule" "telemetry_tempo_from_grafana_ingress" {
  security_group_id            = aws_security_group.yashiro-telemetry.id
  referenced_security_group_id = aws_security_group.yashiro-telemetry-ui.id
  ip_protocol                  = "tcp"
  from_port                    = 3200
  to_port                      = 3200
  description                  = "allow tempo to accept queries from grafana"
}

resource "aws_vpc_security_group_ingress_rule" "telemetry_prometheus_from_otel_ingress" {
  security_group_id            = aws_security_group.yashiro-telemetry.id
  referenced_security_group_id = aws_security_group.yashiro-telemetry-bridge.id
  ip_protocol                  = "tcp"
  from_port                    = 9090
  to_port                      = 9090
  description                  = "allow prometheus to receive metrics from otel collector"
}

resource "aws_vpc_security_group_ingress_rule" "telemetry_prometheus_from_grafana_ingress" {
  security_group_id            = aws_security_group.yashiro-telemetry.id
  referenced_security_group_id = aws_security_group.yashiro-telemetry-ui.id
  ip_protocol                  = "tcp"
  from_port                    = 9090
  to_port                      = 9090
  description                  = "allow prometheus to accept queries from grafana"
}

// === INGRESS/EGRESS TELEMETRY UI (Grafana) ===

resource "aws_vpc_security_group_ingress_rule" "telemetry_ui_grafana_ingress" {
  security_group_id = aws_security_group.yashiro-telemetry-ui.id
  cidr_ipv4         = "0.0.0.0/0"
  ip_protocol       = "tcp"
  from_port         = 3000
  to_port           = 3000
  description       = "allow inbound http access to grafana"
}

resource "aws_vpc_security_group_egress_rule" "telemetry_ui_loki_egress" {
  security_group_id            = aws_security_group.yashiro-telemetry-ui.id
  referenced_security_group_id = aws_security_group.yashiro-telemetry.id
  ip_protocol                  = "tcp"
  from_port                    = 3100
  to_port                      = 3100
  description                  = "allow grafana to query loki"
}

resource "aws_vpc_security_group_egress_rule" "telemetry_ui_tempo_egress" {
  security_group_id            = aws_security_group.yashiro-telemetry-ui.id
  referenced_security_group_id = aws_security_group.yashiro-telemetry.id
  ip_protocol                  = "tcp"
  from_port                    = 3200
  to_port                      = 3200
  description                  = "allow grafana to query tempo"
}

resource "aws_vpc_security_group_egress_rule" "telemetry_ui_prometheus_egress" {
  security_group_id            = aws_security_group.yashiro-telemetry-ui.id
  referenced_security_group_id = aws_security_group.yashiro-telemetry.id
  ip_protocol                  = "tcp"
  from_port                    = 9090
  to_port                      = 9090
  description                  = "allow grafana to query prometheus"
}
