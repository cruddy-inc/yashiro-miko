data "aws_iam_role" "yashiro-exec-role" {
  name = "yashiro-exec-${var.env}-role"
}

data "aws_iam_role" "yashiro-task-role" {
  name = "yashiro-task-${var.env}-role"
}

data "aws_caller_identity" "yashiro-miko-ci" {}
data "aws_region" "yashiro-miko-r" {}
