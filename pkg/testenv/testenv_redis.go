package testenv

import (
	"context"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/log"

	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"
)

// Find documentation at: https://pkg.go.dev/github.com/testcontainers/testcontainers-go/modules/redis#example-Run
func RunRedis(ctx context.Context) (*tcredis.RedisContainer, error) {
	return tcredis.Run(ctx,
		"redis:8.10-alpine",
		tcredis.WithSnapshotting(10, 1),
		testcontainers.WithLogger(log.NewNoopLogger()),
	)
}
