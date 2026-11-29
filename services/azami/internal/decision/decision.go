package decision

import (
	db "azami/internal/db/sqlc"

	"github.com/redis/go-redis/v9"
)

type Decision struct {
	Queries *db.Queries
	Redis   *redis.Client
}

func New(queries *db.Queries, redis *redis.Client) *Decision {
	return &Decision{
		Queries: queries,
		Redis:   redis,
	}
}
