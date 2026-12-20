data "aws_ssm_parameter" "db_password" {
  name            = "yashi-miko/${var.env}/DATABASE_PASSWORD"
  with_decryption = true
}

resource "aws_db_instance" "yashiro-database" {
  identifier        = "yashiro-${var.env}-db"
  allocated_storage = 30
  db_name           = "yashiro-db"
  engine            = "postgres"
  engine_version    = "18"
  storage_type      = "gp3"
  instance_class    = var.env == "prod" ? "db.t4g.medium" : "db.t4g.micro"
  username          = "yashiro_admin"
  password          = data.aws_ssm_parameter.db_password.value

  multi_az               = false
  vpc_security_group_ids = [var.security_group["database"]]
}
