package testenv

import (
	"context"

	"github.com/testcontainers/testcontainers-go/modules/kafka"
)

func RunKafka(ctx context.Context) (*kafka.KafkaContainer, error) {
	return kafka.Run(ctx,
		"confluentinc/cp-kafka:7.8.0",
		kafka.WithClusterID("test-cluster"),
	)
}
