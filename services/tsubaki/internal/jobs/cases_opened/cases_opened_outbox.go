package casesopened

import (
	"context"
	"errors"
	"log/slog"
	"pkg/errlog"
	"pkg/failure"
	"pkg/observability"
	db "tsubaki/internal/db/sqlc"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel"
)

type CasesOpenedOutboxWorker struct {
	river.WorkerDefaults[CasesOpenedOutboxArgs]
	Metrics *observability.Metrics
	Queries *db.Queries
	Kafka   *kgo.Client
}

func (c *CasesOpenedOutboxWorker) Work(ctx context.Context, job *river.Job[CasesOpenedOutboxArgs]) error {
	return c.Metrics.Run(ctx, c.work)
}

func (c *CasesOpenedOutboxWorker) work(ctx context.Context) (bool, error) {
	log := slog.With(slog.String("op", "cases_opened_outbox"))
	ctx = observability.SetLogger(ctx, log)

	tracer := otel.Tracer("tsubaki/internal/jobs/kafka")
	rootCtx, rootSpan := tracer.Start(ctx, "cases.opened.outbox.start")
	defer rootSpan.End()

	fetchKafkaCtx, fetchKafkaSpan := tracer.Start(rootCtx, "cases.opened.failed.fetch")
	defer fetchKafkaSpan.End()

	fail, err := c.Queries.GetFailedCasesOpened(fetchKafkaCtx)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			log.Debug("no rows inside cases opened to fetch")
			return false, nil
		}
		err = failure.Wrap("tsubaki.database.cases.opened.failed.fetch", err)
		return errlog.Database(fetchKafkaCtx, nil, "cases_opened_failed_fetch", err), err
	}

	insertKafkaCtx, insertKafkaSpan := tracer.Start(rootCtx, "cases.opened.kafka.produce")
	defer insertKafkaSpan.End()
	var failed bool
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
			failed = errlog.Kafka(insertKafkaCtx, nil, "cases_opened_produce", err) || failed
			continue
		}

		if err := c.Queries.InsertCasesOpenedPublished(insertKafkaCtx, b.CaseID); err != nil {
			_ = c.Queries.UpdateCasesOpenedDeathApproach(ctx, b.CaseID)
			failed = errlog.Database(insertKafkaCtx, nil, "cases_opened_published", err) || failed
			continue
		}
	}

	return failed, nil
}
