package decision

import (
	db "azami/internal/db/sqlc"
	"pkg/intercept"
	"tsubaki/domain"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

type Decision struct {
	Pool      *pgxpool.Pool
	Queries   *db.Queries
	SecretKey intercept.Loader[domain.Reroll]
	Redis     *redis.Client
}

func New(pool *pgxpool.Pool, redis *redis.Client, secretKey intercept.Loader[domain.Reroll]) *Decision {
	return &Decision{
		Pool: pool, Queries: db.New(pool),
		Redis:     redis,
		SecretKey: secretKey,
	}
}
