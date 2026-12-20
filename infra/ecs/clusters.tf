// FIND DOCUMENTATION: https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/ecs_cluster
resource "aws_ecs_cluster" "services_cluster" {
  name = "yashiro-miko-services-${var.env}-cluster"

  setting {
    name  = "containerInsights"
    value = "disabled"
  }

  configuration {
    execute_command_configuration {
      logging = "NONE"
    }
  }
}
