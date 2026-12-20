data "aws_ecs_task_definition" "yashiro-services-td" {
  count           = length(var.services)
  task_definition = var.services[count.index]
}
