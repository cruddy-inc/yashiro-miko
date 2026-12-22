resource "aws_ecs_service" "yashiro-yaotose-service" {
  name            = "yashiro-miko-yaotose-${var.env}-service"
  cluster         = aws_ecs_cluster.services_cluster.id
  task_definition = data.aws_ecs_task_definition.yashiro-services-td[0].arn
  desired_count   = var.env == "prod" ? 3 : 1

  launch_type = "FARGATE"

  network_configuration {
    subnets          = var.subnet["public"]
    security_groups  = [var.security_group["public-backend"]]
    assign_public_ip = true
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

  network_configuration {
    subnets          = var.subnet["private"]
    security_groups  = [var.security_group["private-backend"]]
    assign_public_ip = false
  }
}

resource "aws_ecs_service" "yashiro-azami-service" {
  name            = "yashiro-miko-azami-${var.env}-service"
  cluster         = aws_ecs_cluster.services_cluster.id
  task_definition = data.aws_ecs_task_definition.yashiro-services-td[2].arn
  desired_count   = 1

  network_configuration {
    subnets          = var.subnet["private"]
    security_groups  = [var.security_group["private-backend"]]
    assign_public_ip = false
  }
}

resource "aws_ecs_service" "yashiro-oumi-service" {
  name            = "yashiro-miko-oumi-${var.env}-service"
  cluster         = aws_ecs_cluster.services_cluster.id
  task_definition = data.aws_ecs_task_definition.yashiro-services-td[3].arn
  desired_count   = 1

  network_configuration {
    subnets          = var.subnet["private"]
    security_groups  = [var.security_group["private-backend"]]
    assign_public_ip = false
  }
}

// === TELEMETRY SERVICES ===

resource "aws_service_discovery_http_namespace" "telemetry" {
  name = "yashiro-telemetry-${var.env}"
}

resource "aws_ecs_service" "yashiro-loki-service" {
  name            = "yashiro-miko-loki-${var.env}-service"
  cluster         = aws_ecs_cluster.services_cluster.id
  task_definition = aws_ecs_task_definition.yashiro-telemetry-loki-td.arn
  launch_type     = "EC2"
  desired_count   = 1

  network_configuration {
    subnets          = var.subnet["private"]
    security_groups  = [var.security_group["telemetry"]]
    assign_public_ip = false
  }

  service_connect_configuration {
    enabled   = true
    namespace = aws_service_discovery_http_namespace.telemetry.arn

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

  network_configuration {
    subnets          = var.subnet["private"]
    security_groups  = [var.security_group["telemetry"]]
    assign_public_ip = false
  }

  service_connect_configuration {
    enabled   = true
    namespace = aws_service_discovery_http_namespace.telemetry.arn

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

resource "aws_ecs_service" "yashiro-grafana-service" {
  name            = "yashiro-miko-grafana-${var.env}-service"
  cluster         = aws_ecs_cluster.services_cluster.id
  task_definition = aws_ecs_task_definition.yashiro-telemetry-grafana-td.arn
  launch_type     = "EC2"
  desired_count   = 1

  network_configuration {
    subnets          = var.subnet["private"]
    security_groups  = [var.security_group["telemetry-ui"]]
    assign_public_ip = false
  }

  service_connect_configuration {
    enabled   = true
    namespace = aws_service_discovery_http_namespace.telemetry.arn
  }
}
