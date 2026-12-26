resource "aws_service_discovery_http_namespace" "yashiro-sd" {
  name = "yashiro-${var.env}"
}

resource "aws_ecs_service" "yashiro-yaotose-service" {
  name            = "yashiro-miko-yaotose-${var.env}-service"
  cluster         = aws_ecs_cluster.services_cluster.id
  task_definition = data.aws_ecs_task_definition.yashiro-services-td[0].arn
  desired_count   = var.env == "prod" ? 3 : 1

  launch_type = "FARGATE"

  for_each = toset(var.security_group["public-backend"])

  network_configuration {
    subnets          = var.subnet["public"]
    security_groups  = each.value
    assign_public_ip = true
  }

  service_connect_configuration {
    namespace = aws_service_discovery_http_namespace.yashiro-sd.arn
    enabled   = true

    service {
      port_name      = "yaotose-port"
      discovery_name = "yaotose"
      client_alias {
        dns_name = "yaotose"
        port     = 8080
      }
    }
  }

  lifecycle {
    ignore_changes = [task_definition]
  }
}

resource "aws_ecs_service" "yashiro-tsubaki-service" {
  name            = "yashiro-miko-tsubaki-${var.env}-service"
  cluster         = aws_ecs_cluster.services_cluster.id
  task_definition = data.aws_ecs_task_definition.yashiro-services-td[1].arn
  desired_count   = var.env == "prod" ? 2 : 1

  launch_type = "FARGATE"

  for_each = toset(var.security_group["private-backend"])

  network_configuration {
    subnets          = var.subnet["private"]
    security_groups  = each.value
    assign_public_ip = false
  }

  service_connect_configuration {
    namespace = aws_service_discovery_http_namespace.yashiro-sd.arn
    enabled   = true

    service {
      port_name      = "tsubaki-port"
      discovery_name = "tsubaki"
      client_alias {
        dns_name = "tsubaki"
        port     = 50051
      }
    }
  }

  lifecycle {
    ignore_changes = [task_definition]
  }
}

resource "aws_ecs_service" "yashiro-azami-service" {
  name            = "yashiro-miko-azami-${var.env}-service"
  cluster         = aws_ecs_cluster.services_cluster.id
  task_definition = data.aws_ecs_task_definition.yashiro-services-td[2].arn
  desired_count   = 1

  launch_type = "FARGATE"

  for_each = toset(var.security_group["private-backend"])

  network_configuration {
    subnets          = var.subnet["private"]
    security_groups  = each.value
    assign_public_ip = false
  }

  service_connect_configuration {
    namespace = aws_service_discovery_http_namespace.yashiro-sd.arn
    enabled   = true

    service {
      port_name      = "azami-port"
      discovery_name = "azami"
      client_alias {
        dns_name = "azami"
        port     = 8081
      }
    }
  }

  lifecycle {
    ignore_changes = [task_definition]
  }
}

resource "aws_ecs_service" "yashiro-oumi-service" {
  name            = "yashiro-miko-oumi-${var.env}-service"
  cluster         = aws_ecs_cluster.services_cluster.id
  task_definition = data.aws_ecs_task_definition.yashiro-services-td[3].arn
  desired_count   = 1

  launch_type = "FARGATE"

  for_each = toset(var.security_group["private-backend"])

  network_configuration {
    subnets          = var.subnet["private"]
    security_groups  = each.value
    assign_public_ip = false
  }

  lifecycle {
    ignore_changes = [task_definition]
  }
}

// === TELEMETRY SERVICES ===

resource "aws_ecs_service" "yashiro-otelcol-service" {
  name            = "yashiro-miko-otelcol-${var.env}-service"
  cluster         = aws_ecs_cluster.services_cluster.id
  task_definition = aws_ecs_task_definition.yashiro-telemetry-otelcol-td.arn
  launch_type     = "EC2"
  desired_count   = 1

  for_each = toset(var.security_group["telemetry-bridge"])

  network_configuration {
    subnets          = var.subnet["private"]
    security_groups  = each.value
    assign_public_ip = false
  }

  service_connect_configuration {
    enabled   = true
    namespace = aws_service_discovery_http_namespace.yashiro-sd.arn

    service {
      port_name      = "otelcol-otlp-http"
      discovery_name = "otelcol-otlp"
      client_alias {
        dns_name = "otelcol-otlp"
        port     = 4318
      }
    }
  }
}

resource "aws_ecs_service" "yashiro-loki-service" {
  name            = "yashiro-miko-loki-${var.env}-service"
  cluster         = aws_ecs_cluster.services_cluster.id
  task_definition = aws_ecs_task_definition.yashiro-telemetry-loki-td.arn
  launch_type     = "EC2"
  desired_count   = 1

  for_each = toset(var.security_group["telemetry"])

  network_configuration {
    subnets          = var.subnet["private"]
    security_groups  = each.value
    assign_public_ip = false
  }

  service_connect_configuration {
    enabled   = true
    namespace = aws_service_discovery_http_namespace.yashiro-sd.arn

    service {
      port_name      = "loki-port"
      discovery_name = "loki"
      client_alias {
        dns_name = "loki"
        port     = 3100
      }
    }
  }
}

resource "aws_ecs_service" "yashiro-tempo-service" {
  name            = "yashiro-miko-tempo-${var.env}-service"
  cluster         = aws_ecs_cluster.services_cluster.id
  task_definition = aws_ecs_task_definition.yashiro-telemetry-tempo-td.arn
  launch_type     = "EC2"
  desired_count   = 1

  for_each = toset(var.security_group["telemetry"])

  network_configuration {
    subnets          = var.subnet["private"]
    security_groups  = each.value
    assign_public_ip = false
  }

  service_connect_configuration {
    enabled   = true
    namespace = aws_service_discovery_http_namespace.yashiro-sd.arn

    service {
      port_name      = "tempo-port"
      discovery_name = "tempo"
      client_alias {
        dns_name = "tempo"
        port     = 3200
      }
    }

    service {
      port_name      = "tempo-otlp-http"
      discovery_name = "tempo-otlp"
      client_alias {
        dns_name = "tempo-otlp"
        port     = 4318
      }
    }
  }
}

resource "aws_ecs_service" "yashiro-prometheus-service" {
  name            = "yashiro-miko-prometheus-${var.env}-service"
  cluster         = aws_ecs_cluster.services_cluster.id
  task_definition = aws_ecs_task_definition.yashiro-telemetry-prometheus-td.arn
  launch_type     = "EC2"
  desired_count   = 1

  for_each = toset(var.security_group["telemetry"])

  network_configuration {
    subnets          = var.subnet["private"]
    security_groups  = each.value
    assign_public_ip = false
  }

  service_connect_configuration {
    enabled   = true
    namespace = aws_service_discovery_http_namespace.yashiro-sd.arn

    service {
      port_name      = "prometheus-port"
      discovery_name = "prometheus"
      client_alias {
        dns_name = "prometheus"
        port     = 9090
      }
    }
  }

}

resource "aws_ecs_service" "yashiro-grafana-service" {
  name            = "yashiro-miko-grafana-${var.env}-service"
  cluster         = aws_ecs_cluster.services_cluster.id
  task_definition = aws_ecs_task_definition.yashiro-telemetry-grafana-td.arn
  launch_type     = "EC2"
  desired_count   = 1

  for_each = toset(var.security_group["telemetry-ui"])

  network_configuration {
    subnets          = var.subnet["private"]
    security_groups  = each.value
    assign_public_ip = false
  }

  service_connect_configuration {
    enabled   = true
    namespace = aws_service_discovery_http_namespace.yashiro-sd.arn
  }
}
