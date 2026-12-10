package httpy

import (
	"pkg/intercept"
	"tsubaki/domain"
	db "yaotose/internal/db/sqlc"
	"yaotose/internal/rules"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

type Yaotose struct {
	SecretKey intercept.Loader[domain.Reroll]
	Redis     *redis.Client
	Queries   *db.Queries
	Pool      *pgxpool.Pool
	Engine    *rules.Engine
	Kafka     intercept.KafkaSync
	Currency  intercept.Loader[domain.Currency]
}

func New(secretKey intercept.Loader[domain.Reroll], redis *redis.Client, queries *db.Queries, pool *pgxpool.Pool, engine *rules.Engine, kafka intercept.KafkaSync, currency intercept.Loader[domain.Currency]) *Yaotose {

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
