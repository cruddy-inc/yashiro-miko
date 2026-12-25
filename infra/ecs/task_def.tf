data "aws_ecs_task_definition" "yashiro-services-td" {
  count           = length(var.services)
  task_definition = var.services[count.index]
}

resource "aws_ecs_task_definition" "yashiro-telemetry-otelcol-td" {
  family                   = "yashiro-miko-${var.env}-otelcol"
  requires_compatibilities = ["EC2"]
  network_mode             = "awsvpc"
  cpu                      = local.cpu
  memory                   = local.memory
  execution_role_arn       = local.execution_role_arn
  task_role_arn            = local.task_role_arn

  container_definitions = jsonencode([
    {
      name                   = "yashiro-miko-${var.env}-otelcol"
      image                  = "${local.registry}/yashiro-miko-otelcol:latest"
      essential              = true
      readonlyRootFilesystem = true
      command                = ["--config=/etc/otelcol-config.yml"]

      portMappings = [
        {
          name          = "otelcol-otlp-http"
          containerPort = 4318
          appProtocol   = "http"
          protocol      = "tcp"
        }
      ]
    }
  ])
}

resource "aws_ecs_task_definition" "yashiro-telemetry-tempo-td" {
  family                   = "yashiro-miko-${var.env}-tempo"
  requires_compatibilities = ["EC2"]
  network_mode             = "awsvpc"
  cpu                      = local.cpu
  memory                   = local.memory
  execution_role_arn       = local.execution_role_arn
  task_role_arn            = local.task_role_arn

  volume {
    name = "tempo-data"
  }

  // MOUNT POINTS: https://github.com/grafana/tempo/blob/main/example/docker-compose/single-binary/docker-compose.yaml
  container_definitions = jsonencode([
    {
      name                   = "yashiro-miko-${var.env}-tempo"
      image                  = "${local.registry}/yashiro-miko-tempo:latest"
      essential              = true
      readonlyRootFilesystem = true
      command                = ["-config.file=/etc/tempo.yaml"]

      portMappings = [
        {
          name          = "tempo-port"
          containerPort = 3200
          appProtocol   = "http"
          protocol      = "tcp"
        },
        {
          name          = "tempo-otlp-http"
          containerPort = 4318
          appProtocol   = "http"
          protocol      = "tcp"
        }
      ]

      mountPoints = [
        {
          sourceVolume  = "tempo-data"
          containerPath = "/var/tempo"
          readOnly      = false
        }
      ]
    }
  ])
}

resource "aws_ecs_task_definition" "yashiro-telemetry-loki-td" {
  family                   = "yashiro-miko-${var.env}-loki"
  requires_compatibilities = ["EC2"]
  network_mode             = "awsvpc"
  cpu                      = local.cpu
  memory                   = local.memory
  execution_role_arn       = local.execution_role_arn
  task_role_arn            = local.task_role_arn

  volume {
    name = "loki-data"
  }

  container_definitions = jsonencode([
    {
      name                   = "yashiro-miko-${var.env}-loki"
      image                  = "${local.registry}/yashiro-miko-loki:latest"
      essential              = true
      readonlyRootFilesystem = true
      command                = ["-config.file=/etc/loki/local-config.yaml"]

      portMappings = [
        {
          name          = "loki-port"
          containerPort = 3100
          appProtocol   = "http"
          protocol      = "tcp"
        }
      ]

      // MOUNT POINTS: https://hub.docker.com/r/grafana/loki
      mountPoints = [
        {
          sourceVolume  = "loki-data"
          containerPath = "/loki"
          readOnly      = false
        }
      ]
    }
  ])
}

resource "aws_ecs_task_definition" "yashiro-telemetry-prometheus-td" {
  family                   = "yashiro-miko-${var.env}-prometheus"
  requires_compatibilities = ["EC2"]
  network_mode             = "awsvpc"
  cpu                      = local.cpu
  memory                   = local.memory
  execution_role_arn       = local.execution_role_arn
  task_role_arn            = local.task_role_arn

  volume {
    name = "prometheus-data"
  }

  container_definitions = jsonencode([
    {
      name                   = "yashiro-miko-${var.env}-prometheus"
      image                  = "${local.registry}/yashiro-miko-prometheus:latest"
      essential              = true
      readonlyRootFilesystem = true
      command                = ["--config.file=/etc/prometheus/prometheus.yml", "--web.enable-remote-write-receiver", "--storage.tsdb.path=/prometheus"]

      portMappings = [
        {
          name          = "prometheus-port"
          containerPort = 9090
          appProtocol   = "http"
          protocol      = "tcp"
        }
      ]

      mountPoints = [
        {
          sourceVolume  = "prometheus-data"
          containerPath = "/prometheus"
          readOnly      = false
        }
      ]
    }
  ])
}

resource "aws_ecs_task_definition" "yashiro-telemetry-grafana-td" {
  family                   = "yashiro-miko-${var.env}-grafana"
  requires_compatibilities = ["EC2"]
  network_mode             = "awsvpc"
  cpu                      = local.cpu
  memory                   = local.memory
  execution_role_arn       = local.execution_role_arn
  task_role_arn            = local.task_role_arn

  volume {
    name = "grafana-data"
  }

  volume {
    name = "grafana-tmp"
  }

  container_definitions = jsonencode([
    {
      name                   = "yashiro-miko-${var.env}-grafana"
      image                  = "${local.registry}/yashiro-miko-grafana:latest"
      essential              = true
      readonlyRootFilesystem = true

      portMappings = [
        {
          name          = "grafana-port"
          containerPort = 3000
          appProtocol   = "http"
          protocol      = "tcp"
        }
      ]

      environment = [
        # Datasources (Service Connect)
        {
          name  = "LOKI_URL"
          value = "http://loki:3100"
        },
        {
          name  = "TEMPO_URL"
          value = "http://tempo:3200"
        },

        # Grafana backend DB -> RDS PostgreSQL
        {
          name  = "GF_DATABASE_TYPE"
          value = "postgres"
        },
        {
          name  = "GF_DATABASE_HOST"
          value = var.grafana_db_endpoint
        },
        {
          name  = "GF_DATABASE_NAME"
          value = var.grafana_db_name
        },
        {
          name  = "GF_DATABASE_USER"
          value = var.grafana_db_username
        },
        {
          name  = "GF_DATABASE_SSL_MODE"
          value = "require"
        }
      ]

      secrets = [
        {
          name      = "GF_DATABASE_PASSWORD"
          valueFrom = var.grafana_db_password
        }
      ]

      mountPoints = [
        {
          sourceVolume  = "grafana-data"
          containerPath = "/var/lib/grafana"
          readOnly      = false
        },
        {
          sourceVolume  = "grafana-tmp"
          containerPath = "/tmp"
          readOnly      = false
        }
      ]
    }
  ])
}
