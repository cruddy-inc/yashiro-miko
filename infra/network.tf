// FIND DOCUMENTATION: https://registry.terraform.io/providers/hashicorp/aws/5.7.0/docs/resources/security_group?lang=typescript

// === SECURITY GROUPS ===

resource "aws_security_group" "backend" {
  name        = "yashiro-backend-${var.env}-sg"
  description = "security group for yashiro-miko backend"
}

resource "aws_security_group" "database" {
  name        = "yashiro-database-${var.env}-sg"
  description = "security group for yashiro-miko postgres database"
}

resource "aws_security_group" "redis" {
  name        = "yashiro-redis-${var.env}-sg"
  description = "security group for yashiro-miko redis"
}

resource "aws_security_group" "telemetry-bridge" {
  name        = "yashiro-telemetry-bridge-${var.env}-sg"
  description = "security group for yashiro-miko otel collector"
}

resource "aws_security_group" "telemetry" {
  name        = "yashiro-telemetry-${var.env}-sg"
  description = "security group for yashiro-miko loki and tempo"
}

resource "aws_security_group" "telemetry-ui" {
  name        = "yashiro-telemetry-ui-${var.env}-sg"
  description = "security group for yashiro-miko grafana"
}

// === INGRESS/EGRESS BACKEND ===

resource "aws_vpc_security_group_egress_rule" "backend_egress_https" {
  security_group_id = aws_security_group.backend.id
  // Allow us to interact with whatever https domain
  cidr_ipv4   = "0.0.0.0/0"
  ip_protocol = "tcp"
  from_port   = 443
  to_port     = 443
  description = "allow outbound https from backend"
}

resource "aws_vpc_security_group_egress_rule" "backend_egress_http_service" {
  security_group_id            = aws_security_group.backend.id
  referenced_security_group_id = aws_security_group.backend.id
  ip_protocol                  = "tcp"
  from_port                    = 8080
  to_port                      = 8081
  description                  = "allow oumi to call yaotose and azami (http)"
}

resource "aws_vpc_security_group_egress_rule" "backend_egress_grpc_service" {
  security_group_id            = aws_security_group.backend.id
  referenced_security_group_id = aws_security_group.backend.id
  ip_protocol                  = "tcp"
  from_port                    = 50051
  to_port                      = 50051
  description                  = "allow miko to call tsubaki (grpc)"
}

resource "aws_vpc_security_group_egress_rule" "backend_egress_database" {
  security_group_id            = aws_security_group.backend.id
  referenced_security_group_id = aws_security_group.database.id
  ip_protocol                  = "tcp"
  from_port                    = 5432
  to_port                      = 5432
  description                  = "allow backend to connect to postgres"
}

resource "aws_vpc_security_group_egress_rule" "backend_egress_redis" {
  security_group_id            = aws_security_group.backend.id
  referenced_security_group_id = aws_security_group.redis.id
  ip_protocol                  = "tcp"
  from_port                    = 6379
  to_port                      = 6379
  description                  = "allow backend to connect to redis"
}

resource "aws_vpc_security_group_egress_rule" "backend_egress_otlp" {
  security_group_id            = aws_security_group.backend.id
  referenced_security_group_id = aws_security_group.telemetry-bridge.id
  ip_protocol                  = "tcp"
  from_port                    = 4317
  to_port                      = 4318
  description                  = "allow backend to send telemetry to otel collector"
}

resource "aws_vpc_security_group_ingress_rule" "backend_ingress_https" {
  security_group_id = aws_security_group.backend.id
  // Allow our backend to take requests from whichever domain
  cidr_ipv4   = "0.0.0.0/0"
  ip_protocol = "tcp"
  from_port   = 443
  to_port     = 443
  description = "allow inbound https to backend"
}

resource "aws_vpc_security_group_ingress_rule" "backend_ingress_http_service" {
  security_group_id            = aws_security_group.backend.id
  referenced_security_group_id = aws_security_group.backend.id
  ip_protocol                  = "tcp"
  from_port                    = 8080
  to_port                      = 8081
  description                  = "allow yaotose and azami to accept http from oumi"
}

resource "aws_vpc_security_group_ingress_rule" "backend_ingress_grpc_service" {
  security_group_id            = aws_security_group.backend.id
  referenced_security_group_id = aws_security_group.backend.id
  ip_protocol                  = "tcp"
  from_port                    = 50051
  to_port                      = 50051
  description                  = "allow tsubaki to accept grpc from miko"
}

// === INGRESS/EGRESS DATABASE ===

resource "aws_vpc_security_group_ingress_rule" "database_ingress" {
  security_group_id            = aws_security_group.database.id
  referenced_security_group_id = aws_security_group.backend.id
  ip_protocol                  = "tcp"
  from_port                    = 5432
  to_port                      = 5432
  description                  = "allow postgres traffic from backend"
}

// === INGRESS/EGRESS REDIS ===

resource "aws_vpc_security_group_ingress_rule" "redis_ingress" {
  security_group_id            = aws_security_group.redis.id
  referenced_security_group_id = aws_security_group.backend.id
  ip_protocol                  = "tcp"
  from_port                    = 6379
  to_port                      = 6379
  description                  = "allow redis traffic from backend"
}

// === INGRESS/EGRESS TELEMETRY BRIDGE (OTel) ===

resource "aws_vpc_security_group_ingress_rule" "telemetry_bridge_ingress" {
  security_group_id            = aws_security_group.telemetry-bridge.id
  referenced_security_group_id = aws_security_group.backend.id
  ip_protocol                  = "tcp"
  from_port                    = 4317
  to_port                      = 4318
  description                  = "allow otlp traffic from backend"
}

resource "aws_vpc_security_group_egress_rule" "telemetry_bridge_loki_egress" {
  security_group_id            = aws_security_group.telemetry-bridge.id
  referenced_security_group_id = aws_security_group.telemetry.id
  ip_protocol                  = "tcp"
  from_port                    = 3100
  to_port                      = 3100
  description                  = "allow otel collector to push logs to loki"
}

resource "aws_vpc_security_group_egress_rule" "telemetry_bridge_tempo_egress" {
  security_group_id            = aws_security_group.telemetry-bridge.id
  referenced_security_group_id = aws_security_group.telemetry.id
  ip_protocol                  = "tcp"
  from_port                    = 4318
  to_port                      = 4318
  description                  = "allow otel collector to push traces to tempo"
}

// === INGRESS/EGRESS TELEMETRY (Loki & Tempo) ===

resource "aws_vpc_security_group_ingress_rule" "telemetry_loki_from_otel_ingress" {
  security_group_id            = aws_security_group.telemetry.id
  referenced_security_group_id = aws_security_group.telemetry-bridge.id
  ip_protocol                  = "tcp"
  from_port                    = 3100
  to_port                      = 3100
  description                  = "allow loki to receive logs from otel collector"
}

resource "aws_vpc_security_group_ingress_rule" "telemetry_loki_from_grafana_ingress" {
  security_group_id            = aws_security_group.telemetry.id
  referenced_security_group_id = aws_security_group.telemetry-ui.id
  ip_protocol                  = "tcp"
  from_port                    = 3100
  to_port                      = 3100
  description                  = "allow loki to accept queries from grafana"
}

resource "aws_vpc_security_group_ingress_rule" "telemetry_tempo_from_otel_ingress" {
  security_group_id            = aws_security_group.telemetry.id
  referenced_security_group_id = aws_security_group.telemetry-bridge.id
  ip_protocol                  = "tcp"
  from_port                    = 4318
  to_port                      = 4318
  description                  = "allow tempo to receive traces from otel collector"
}

resource "aws_vpc_security_group_ingress_rule" "telemetry_tempo_from_grafana_ingress" {
  security_group_id            = aws_security_group.telemetry.id
  referenced_security_group_id = aws_security_group.telemetry-ui.id
  ip_protocol                  = "tcp"
  from_port                    = 3200
  to_port                      = 3200
  description                  = "allow tempo to accept queries from grafana"
}

// === INGRESS/EGRESS TELEMETRY UI (Grafana) ===

resource "aws_vpc_security_group_ingress_rule" "telemetry_ui_grafana_ingress" {
  security_group_id = aws_security_group.telemetry-ui.id
  ip_protocol       = "tcp"
  from_port         = 3000
  to_port           = 3000
  description       = "allow inbound http access to grafana"
}

resource "aws_vpc_security_group_egress_rule" "telemetry_ui_loki_egress" {
  security_group_id            = aws_security_group.telemetry-ui.id
  referenced_security_group_id = aws_security_group.telemetry.id
  ip_protocol                  = "tcp"
  from_port                    = 3100
  to_port                      = 3100
  description                  = "allow grafana to query loki"
}

resource "aws_vpc_security_group_egress_rule" "telemetry_ui_tempo_egress" {
  security_group_id            = aws_security_group.telemetry-ui.id
  referenced_security_group_id = aws_security_group.telemetry.id
  ip_protocol                  = "tcp"
  from_port                    = 3200
  to_port                      = 3200
  description                  = "allow grafana to query tempo"
}
