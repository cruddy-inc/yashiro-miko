package httpy

import (
	db "yaotose/internal/db/sqlc"
	"yaotose/internal/domain"
	"yaotose/internal/rules"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/twmb/franz-go/pkg/kgo"
)

type Yaotose struct {
	SecretKey domain.SecretKeyLoader
	Redis     *redis.Client
	Queries   *db.Queries
	Pool      *pgxpool.Pool
	Engine    *rules.Engine
	Kafka     *kgo.Client
	Currency  domain.CurrencyLoader
}

func New(secretKey domain.SecretKeyLoader, redis *redis.Client, queries *db.Queries, pool *pgxpool.Pool, engine *rules.Engine, kafka *kgo.Client, currency domain.CurrencyLoader) *Yaotose {

	return &Yaotose{
		SecretKey: secretKey,
		Redis:     redis,
		Queries:   queries,
		Pool:      pool,
		Engine:    engine,
		Kafka:     kafka,
		Currency:  currency,
	}
}
