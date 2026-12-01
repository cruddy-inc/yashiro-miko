package testenv

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
)

// Find Documentation: https://pkg.go.dev/github.com/riverqueue/river/rivermigrate#New
func RunRiver(ctx context.Context, tempPool *pgxpool.Pool) error {
	migrator, err := rivermigrate.New(riverpgxv5.New(tempPool), nil)
	if err != nil {
		return err
	}

	_, err = migrator.Migrate(ctx, rivermigrate.DirectionUp, nil)
	if err != nil {
		return err
	}

	return nil
}
