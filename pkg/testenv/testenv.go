package testenv

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/twmb/franz-go/pkg/kgo"
)

type WithService struct {
	WithPostgres bool
	WithRiver    bool
	WithRedis    bool
	WithKafka    bool
}

func NewService(postgres bool, river bool, redis bool, kafka bool) *WithService {
	return &WithService{
		WithPostgres: postgres,
		WithRiver:    river,
		WithRedis:    redis,
		WithKafka:    kafka,
	}
}

func (w *WithService) Main(m *testing.M) {
	os.Exit(w.TestEnv(m))
}

var (
	pgc         *postgres.PostgresContainer
	redisUrl    string
	kafkaBroker []string
	databaseUrl string
)

func (w *WithService) TestEnv(m *testing.M) int {
	ctx := context.Background()
	if !w.WithPostgres && w.WithRiver {
		w.WithPostgres = true
	}

	var pool *pgxpool.Pool
	if w.WithPostgres {
		pg, err := RunPostgres(ctx)
		if err != nil {
			fmt.Fprintf(os.Stderr, "failed to run postgres container: %v", err)
			return 1
		}

		pgc = pg

		url, err := pg.ConnectionString(ctx, "sslmode=disable")
		if err != nil {
			fmt.Fprintf(os.Stderr, "failed to fetch database URL: %v", err)
			return 1
		}

		databaseUrl = url

		pgxConf, err := pgxpool.ParseConfig(url)
		if err != nil {
			fmt.Fprintf(os.Stderr, "failed to parse database URL to config: %v", err)
			return 1
		}

		pool, err = pgxpool.NewWithConfig(ctx, pgxConf)
		if err != nil {
			fmt.Fprintf(os.Stderr, "failed to parse create connection pool: %v", err)
			return 1
		}

		if err := pg.Snapshot(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "failed to run database snapshot: %v", err)
			return 1
		}
	}

	if w.WithRiver {
		err := RunRiver(ctx, pool)
		if err != nil {
			fmt.Fprintf(os.Stderr, "failed to run river migrations: %v", err)
			return 1
		}
	}

	if w.WithRedis {
		redc, err := RunRedis(ctx)
		if err != nil {
			fmt.Fprintf(os.Stderr, "failed to run redis container: %v", err)
			return 1
		}
		defer func() {
			_ = testcontainers.TerminateContainer(redc)
		}()

		redisUrl, err = redc.ConnectionString(ctx)
		if err != nil {
			fmt.Fprintf(os.Stderr, "failed to fetch redis URL: %v", err)
			return 1
		}
	}

	if w.WithKafka {
		kafc, err := RunKafka(ctx)
		if err != nil {
			fmt.Fprintf(os.Stderr, "failed to run kafka container: %v", err)
			return 1
		}
		defer func() {
			_ = testcontainers.TerminateContainer(kafc)
		}()

		kafkaBroker, err = kafc.Brokers(ctx)
		if err != nil {
			fmt.Fprintf(os.Stderr, "failed to fetch kafka brokers: %v", err)
			return 1
		}
	}

	return m.Run()
}

func NewEnv(t *testing.T) (*pgxpool.Pool, *redis.Client, *kgo.Client) {
	t.Helper()

	if pgc == nil {
		t.Fatal("testenv: call testenv.Main(m) from TestMain first")
	}

	ctx := context.Background()
	if err := pgc.Restore(ctx); err != nil {
		t.Fatalf("testenv: failed to restore database snapshot: %v", err)
	}

	pool, err := pgxpool.New(ctx, databaseUrl)
	if err != nil {
		t.Fatalf("testenv: failed to create test pool: %v", err)
	}
	t.Cleanup(pool.Close)

	redOpt, err := redis.ParseURL(redisUrl)
	if err != nil {
		t.Fatalf("testenv: failed to parse redis URL: %v", err)
	}

	rdb := redis.NewClient(redOpt)
	t.Cleanup(func() {
		err := rdb.Close()
		if err != nil {
			t.Fatalf("testenv: faled to close redis client: %v", err)
		}
	})

	if err := rdb.FlushAll(ctx).Err(); err != nil {
		t.Fatalf("testenv: failed to flush redis: %v", err)
	}

	kfk, err := kgo.NewClient(kgo.SeedBrokers(kafkaBroker...))
	if err != nil {
		t.Fatalf("testenv: failed to create kafka client: %v", err)
	}
	t.Cleanup(kfk.Close)

	if err := kfk.Flush(ctx); err != nil {
		t.Fatalf("testenv: failed to flush kafka: %v", err)
	}

	return pool, rdb, kfk
}
