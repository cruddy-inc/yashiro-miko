package testenv

import (
	"context"
	"fmt"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/log"
	"github.com/testcontainers/testcontainers-go/modules/kafka"
)

func RunKafka(ctx context.Context) (*kafka.KafkaContainer, error) {
	container, err := kafka.Run(ctx,
		"confluentinc/cp-kafka:7.8.0",
		kafka.WithClusterID("test-cluster"),
		testcontainers.WithLogger(log.NewNoopLogger()),
	)
	if err != nil {
		return nil, err
	}

	for _, topic := range []string{"cases.opened", "cases.closed"} {
		exitCode, _, err := container.Exec(ctx, []string{
			"kafka-topics",
			"--bootstrap-server", "localhost:9092",
			"--create",
			"--if-not-exists",
			"--topic", topic,
			"--partitions", "1",
			"--replication-factor", "1",
		})
		if err != nil {
			return nil, fmt.Errorf("create Kafka topic %q: %w", topic, err)
		}
		if exitCode != 0 {
			return nil, fmt.Errorf("create Kafka topic %q exited with code %d", topic, exitCode)
		}
	}

	return container, nil
}
