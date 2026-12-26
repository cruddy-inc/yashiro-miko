// FIND DOCUMENTATION: https://registry.terraform.io/providers/hashicorp/aws/latest/docs/data-sources/iam_policy_document.html#basic-example
// FIND DOCUMENTATION: https://medium.com/@khantanseer/terraform-guide-to-iam-policies-the-two-cases-you-need-to-know-07cb8f76afee

data "aws_iam_policy_document" "yashiro-miko-gha-permissions" {
  // FIND DOCUMENTATION: https://docs.aws.amazon.com/AmazonECR/latest/userguide/security_iam_id-based-policy-examples.html#security_iam_id-based-policy-examples-access-one-bucket
  statement {
    effect    = "Allow"
    actions   = ["ecr:GetAuthorizationToken"]
    resources = ["*"]
  }

  statement {
    effect = "Allow"

    actions = [
      "ecr:BatchCheckLayerAvailability",
      "ecr:GetDownloadUrlForLayer",
      "ecr:GetRepositoryPolicy",
      "ecr:DescribeRepositories",
      "ecr:ListImages",
      "ecr:DescribeImages",
      "ecr:BatchGetImage",
      "ecr:InitiateLayerUpload",
      "ecr:UploadLayerPart",
      "ecr:CompleteLayerUpload",
      "ecr:PutImage"
    ]

    resources = [aws_ecr_repository.yashiro-miko-repo.arn]
  }
}

// FIND DOCUMENTATION: https://12footsteps.medium.com/revolutionizing-ci-cd-security-a-complete-guide-to-openid-connect-in-github-actions-fef32605e01c
data "aws_iam_policy_document" "yashiro-miko-gha-trust" {
  statement {
    effect = "Allow"

    principals {
      type        = "Federated"
      identifiers = ["arn:aws:iam::${data.aws_caller_identity.yashiro-identity.account_id}:oidc-provider/token.actions.githubusercontent.com"]
    }

    actions = ["sts:AssumeRoleWithWebIdentity"]

    condition {
      test     = "StringEquals"
      variable = "token.actions.githubusercontent.com:aud"
      values   = ["sts.amazonaws.com"]
    }

    condition {
      test     = "StringEquals"
      variable = "token.actions.githubusercontent.com:sub"
      values   = ["repo:cruddy-inc@304779305/yashiro-miko@1458816218:environment:${var.env}"]
    }
  }
}

resource "aws_iam_policy" "yashiro-miko-gha-policy" {
  name   = "yashiro-miko-${var.env}-gha-policy"
  policy = data.aws_iam_policy_document.yashiro-miko-gha-permissions.json
}

resource "aws_iam_role" "yashiro-miko-gha-role" {
  name               = "yashiro-miko-${var.env}-gha-role"
  assume_role_policy = data.aws_iam_policy_document.yashiro-miko-gha-trust.json
}

resource "aws_iam_role_policy_attachment" "yashiro-miko-gha-pa" {
  role       = aws_iam_role.yashiro-miko-gha-role.name
  policy_arn = aws_iam_policy.yashiro-miko-gha-policy.arn
}
