package kafka

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"pkg/errlog"
	"pkg/failure"
	"pkg/logger"
	db "tsubaki/internal/db/sqlc"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel"
)

type CasesOpenedOutboxWorker struct {
	river.WorkerDefaults[CasesOpenedOutboxArgs]
	Queries *db.Queries
	Kafka   *kgo.Client
}

func (c *CasesOpenedOutboxWorker) Work(ctx context.Context, job *river.Job[CasesOpenedOutboxArgs]) error {
	log := slog.With(slog.String("op", "cases_opened_outbox"))
	ctx = logger.SetLogger(ctx, log)

	tracer := otel.Tracer("tsubaki/internal/jobs/kafka")
	rootCtx, rootSpan := tracer.Start(ctx, "cases.opened.outbox.start")
	defer rootSpan.End()

	fetchKafkaCtx, fetchKafkaSpan := tracer.Start(rootCtx, "cases.opened.failed.fetch")
	defer fetchKafkaSpan.End()

	fail, err := c.Queries.GetFailedCasesOpened(fetchKafkaCtx)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			log.Debug("no rows inside cases opened to fetch")
			return nil
		}
		err = failure.Wrap("tsubaki.database.cases.opened.failed.fetch", err)
		errlog.Database(fetchKafkaCtx, nil, "cases_opened_failed_fetch", err)
		return err
	}

	insertKafkaCtx, insertKafkaSpan := tracer.Start(rootCtx, "cases.opened.kafka.produce")
	defer insertKafkaSpan.End()
	for i := 0; i < len(fail); i++ {
		b := fail[i]

		if b.Status != "PENDING" {
			continue
		}

		record := &kgo.Record{
			Topic: b.KafkaTopic,
			Key:   b.KafkaCase,
			Value: b.Payload,
		}

		if err := c.Kafka.ProduceSync(insertKafkaCtx, record).FirstErr(); err != nil {
			_ = c.Queries.UpdateCasesOpenedDeathApproach(ctx, b.CaseID)
			log.Debug(fmt.Sprintf("failed to insert Kafka record: %v", err))
			continue
		}

		if err := c.Queries.InsertCasesOpenedPublished(insertKafkaCtx, b.CaseID); err != nil {
			_ = c.Queries.UpdateCasesOpenedDeathApproach(ctx, b.CaseID)
			log.Debug(fmt.Sprintf("failed to insert the cases as published: %v", err))
			continue
		}
	}

	return nil
}
