package httpa

import (
	db "azami/internal/db/sqlc"
)

type Azami struct {
	Queries *db.Queries
}

func New(queries *db.Queries) *Azami {
	return &Azami{
		Queries: queries,
	}
}
