data "aws_ssm_parameter" "db_password" {
  name            = "/yashiro-miko/${var.env}/DATABASE_PASSWORD"
  with_decryption = true
}

data "aws_ssm_parameter" "grafana_db_password" {
  name            = "/yashiro-miko/${var.env}/GRAFANA_DATABASE_PASSWORD"
  with_decryption = true
}

resource "aws_db_instance" "yashiro-database" {
  identifier        = "yashiro-${var.env}-db"
  allocated_storage = 30
  db_name           = "yashiro_db"
  engine            = "postgres"
  engine_version    = "18"
  storage_type      = "gp3"
  instance_class    = var.env == "prod" ? "db.t4g.medium" : "db.t4g.micro"
  username          = "yashiro_admin"
  password          = data.aws_ssm_parameter.db_password.value

  multi_az               = false
  vpc_security_group_ids = [var.security_group["database"]]
}

resource "aws_db_instance" "yashiro-grafana-database" {
  identifier        = "yashiro-grafana-${var.env}-db"
  allocated_storage = 20
  db_name           = "grafana"
  engine            = "postgres"
  engine_version    = "18"
  storage_type      = "gp3"
  instance_class    = "db.t4g.micro"
  username          = "grafana_admin"
  password          = data.aws_ssm_parameter.grafana_db_password.value

  multi_az               = false
  storage_encrypted      = true
  vpc_security_group_ids = [var.security_group["database"]]
}
