resource "aws_msk_cluster" "yashiro-kafka" {
  cluster_name           = "yashiro-miko-${var.env}-kafka"
  kafka_version          = "4.1.x.kraft"
  number_of_broker_nodes = var.env == "prod" ? 4 : 2

  broker_node_group_info {
    instance_type  = var.env == "prod" ? "kafka.m5.large" : "kafka.t3.small"
    client_subnets = var.subnet["private"]

    storage_info {
      ebs_storage_info {
        volume_size = var.env == "prod" ? 200 : 20
      }
    }

    security_groups = [var.security_group["kafka"]]
  }

  // FIND DOCUMENTATION: https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/msk_cluster#client_authentication-block
  client_authentication {
    sasl {
      iam = true
    }
  }

  // FIND DOCUMENTATION: https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/msk_cluster#encryption_info-block
  encryption_info {
    encryption_in_transit {
      client_broker = "TLS"
      in_cluster    = true
    }
  }
}
