output "grafana_db_endpoint" {
  description = "address:port string ready for GF_DATABASE_HOST"
  value       = aws_db_instance.yashiro-grafana-database.endpoint
}

output "grafana_db_address" {
  value = aws_db_instance.yashiro-grafana-database.address
}

output "grafana_db_port" {
  value = aws_db_instance.yashiro-grafana-database.port
}

output "grafana_db_name" {
  value = aws_db_instance.yashiro-grafana-database.db_name
}

output "grafana_db_username" {
  value = aws_db_instance.yashiro-grafana-database.username
}

output "grafana_db_password_arn" {
  description = "ARN of the Grafana DB password parameter/secret"
  value       = data.aws_ssm_parameter.grafana_db_password.arn
}
