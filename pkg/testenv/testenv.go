package testenv

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/testcontainers/testcontainers-go"
	tcLog "github.com/testcontainers/testcontainers-go/log"
	"github.com/testcontainers/testcontainers-go/modules/kafka"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"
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
	redc        *tcredis.RedisContainer
	kfkc        *kafka.KafkaContainer
	redisUrl    *string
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
			_, _ = fmt.Fprintf(os.Stderr, "failed to run postgres container: %v", err)
			return 1
		}

		pgc = pg

		url, err := pg.ConnectionString(ctx, "sslmode=disable")
		if err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "failed to fetch database URL: %v", err)
			return 1
		}

		databaseUrl = url

		pgxConf, err := pgxpool.ParseConfig(url)
		if err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "failed to parse database URL to config: %v", err)
			return 1
		}

		pool, err = pgxpool.NewWithConfig(ctx, pgxConf)
		if err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "failed to parse create connection pool: %v", err)
			return 1
		}
	}

	if w.WithRiver {
		err := RunRiver(ctx, pool)
		if err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "failed to run river migrations: %v", err)
			return 1
		}
	}

	if pool != nil {
		pool.Close()
	}

	if w.WithPostgres {
		if err := pgc.Snapshot(ctx); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "failed to run database snapshot: %v", err)
			return 1
		}
	}

	if w.WithRedis {
		red, err := RunRedis(ctx)
		if err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "failed to run redis container: %v", err)
			return 1
		}

		redc = red

		redUrl, err := red.ConnectionString(ctx)
		if err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "failed to fetch redis URL: %v", err)
			return 1
		}
		redisUrl = &redUrl
	}

	if w.WithKafka {
		kafc, err := RunKafka(ctx)
		if err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "failed to run kafka container: %v", err)
			return 1
		}

		kfkc = kafc

		kafkaBroker, err = kafc.Brokers(ctx)
		if err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "failed to fetch kafka brokers: %v", err)
			return 1
		}
	}

	if m == nil {
		return 0
	}
	return m.Run()
}

type Env struct {
	Pool  *pgxpool.Pool
	Redis *redis.Client
	Kafka *kgo.Client
}

func (e *Env) Close() error {
	if e == nil {
		return nil
	}

	var err error
	if e.Kafka != nil {
		e.Kafka.Close()
	}
	if e.Redis != nil {
		if closeErr := e.Redis.Close(); closeErr != nil {
			err = fmt.Errorf("testenv: failed to close redis client: %w", closeErr)
		}
	}
	if e.Pool != nil {
		e.Pool.Close()
	}

	return err
}

func (WithService) Shutdown() {
	if kfkc != nil {
		_ = testcontainers.TerminateContainer(kfkc)
	}
	if redc != nil {
		_ = testcontainers.TerminateContainer(redc)
	}
	if pgc != nil {
		_ = testcontainers.TerminateContainer(pgc)
	}
}

func NewEnv() (env *Env, err error) {
	ctx := context.Background()

	var pool *pgxpool.Pool
	if pgc != nil {
		var err error
		if err = pgc.Restore(ctx); err != nil {
			return nil, fmt.Errorf("testenv: failed to restore database snapshot: %v", err)
		}

		pool, err = pgxpool.New(ctx, databaseUrl)
		if err != nil {
			return nil, fmt.Errorf("testenv: failed to create test pool: %v", err)
		}
	}

	var rdb *redis.Client
	if redisUrl != nil {
		redOpt, err := redis.ParseURL(*redisUrl)
		if err != nil {
			return nil, fmt.Errorf("testenv: failed to parse redis URL: %v", err)
		}

		rdb = redis.NewClient(redOpt)

		if err := rdb.FlushAll(ctx).Err(); err != nil {
			return nil, fmt.Errorf("testenv: failed to flush redis: %v", err)
		}
	}

	var kfk *kgo.Client
	if len(kafkaBroker) > 0 {
		var err error
		kfk, err = kgo.NewClient(
			kgo.SeedBrokers(kafkaBroker...),
			kgo.DisableAutoCommit(),
			kgo.ConsumerGroup("azami"),
			kgo.ConsumeTopics("cases.closed"),
		)
		if err != nil {
			return nil, fmt.Errorf("testenv: failed to create kafka client: %v", err)
		}

		if err := kfk.Flush(ctx); err != nil {
			return nil, fmt.Errorf("testenv: failed to flush kafka: %v", err)
		}
	}

	return &Env{
		Pool:  pool,
		Redis: rdb,
		Kafka: kfk,
	}, nil
}

func init() {
	tcLog.SetDefault(tcLog.NewNoopLogger())
}
