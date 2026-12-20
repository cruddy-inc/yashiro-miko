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
