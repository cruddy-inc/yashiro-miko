locals {
  cpu                = var.env == "prod" ? "512" : "256"
  memory             = var.env == "prod" ? "1024" : "512"
  execution_role_arn = data.aws_iam_role.yashiro-exec-role.arn
  task_role_arn      = data.aws_iam_role.yashiro-task-role.arn
  registry           = "${data.aws_caller_identity.yashiro-miko-ci.account_id}.dkr.ecr.${data.aws_region.yashiro-miko-r.region}.amazonaws.com"
}
