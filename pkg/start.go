package pkg

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/twmb/franz-go/pkg/kgo"
)

type Options struct {
	Pool  *pgxpool.Pool
	Redis *redis.Client
	Kafka *kgo.Client
}
