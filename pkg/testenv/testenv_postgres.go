package testenv

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/log"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

// Find documentation at: https://pkg.go.dev/github.com/testcontainers/testcontainers-go/modules/postgres#example-Run
func RunPostgres(ctx context.Context) (*postgres.PostgresContainer, error) {

	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		return nil, errors.New("testenv: failed to get current path")
	}

	dir := filepath.Dir(thisFile)

	oMigrationPath := filepath.Join(dir, "..", "..", "services", "oumi", "internal", "db", "migrations", "*.sql")
	oMigrationFiles, err := filepath.Glob(oMigrationPath)
	if err != nil {
		return nil, err
	}
	if len(oMigrationFiles) <= 0 {
		return nil, fmt.Errorf("testenv: missing migration files at %s", oMigrationPath)
	}

	yMigrationPath := filepath.Join(dir, "..", "..", "services", "yaotose", "internal", "db", "migrations", "*.sql")
	yMigrationFiles, err := filepath.Glob(yMigrationPath)
	if err != nil {
		return nil, err
	}
	if len(yMigrationFiles) <= 0 {
		return nil, fmt.Errorf("testenv: missing migration files at %s", yMigrationPath)
	}

	aMigrationPath := filepath.Join(dir, "..", "..", "services", "azami", "internal", "db", "migrations", "*.sql")
	aMigrationFiles, err := filepath.Glob(aMigrationPath)
	if err != nil {
		return nil, err
	}
	if len(aMigrationFiles) <= 0 {
		return nil, fmt.Errorf("testenv: missing migration files at %s", aMigrationPath)
	}

	migrationFiles := slices.Concat(yMigrationFiles, aMigrationFiles, oMigrationFiles)

	return postgres.Run(ctx,
		"postgres:18-alpine",
		postgres.WithDatabase("tests"),
		postgres.WithUsername("test"),
		postgres.WithPassword("inarizushi"),
		postgres.WithInitScripts(migrationFiles...),
		testcontainers.WithLogger(log.NewNoopLogger()),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).WithStartupTimeout(10*time.Second),
		),
	)
}
