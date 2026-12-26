module "network" {
  source = "./network"

  env              = var.env
  vpc_cidr         = "10.0.0.0/16"
  pub_subnet_cidr  = ["10.0.1.0/24", "10.0.2.0/24"]
  priv_subnet_cidr = ["10.0.3.0/24", "10.0.4.0/24"]
}

module "ecs" {
  source = "./ecs"

  env                 = var.env
  vpc                 = module.network.yashiro_vpc_id
  subnet              = module.network.yashiro_subnets_ids
  security_group      = module.network.yashiro_security_group_ids
  services            = ["yaotose", "tsubaki", "azami", "oumi"]
  grafana_db_endpoint = module.non_ecs.grafana_db_endpoint
  grafana_db_address  = module.non_ecs.grafana_db_address
  grafana_db_port     = module.non_ecs.grafana_db_port
  grafana_db_name     = module.non_ecs.grafana_db_name
  grafana_db_username = module.non_ecs.grafana_db_username
  grafana_db_password = module.non_ecs.grafana_db_password_arn
}

module "non_ecs" {
  source = "./non_ecs"

  env            = var.env
  security_group = module.network.yashiro_security_group_ids
  subnet         = module.network.yashiro_subnets_ids
}

module "ecr" {
  source = "./ecr"

  env    = var.env
  region = var.region
}
