// Whole utility: Poll cases.opened from Kafka
package consumer

import (
	db "azami/internal/db/sqlc"
	"azami/internal/domain"
	mikov1 "azami/internal/gen/miko/v1"
	"azami/internal/normalize"
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"pkg/errlog"
	"pkg/failure"
	"pkg/logger"
	"strings"

	"github.com/bytedance/sonic"
	"github.com/jackc/pgx/v5"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel"
	"google.golang.org/protobuf/proto"
)

var (
	decMap = map[string]int{
		"UNSPECIFIED":         0,
		"PASS":                1,
		"STEP_UP":             2,
		"HOLD":                3,
		"BLOCK":               4,
		"ESCALATE_TO_ANALYST": 5,
	}

	decList = []string{"UNSPECIFIED", "PASS", "STEP_UP", "HOLD", "BLOCK", "ESCALATE_TO_ANALYST"}
)

func (c *Consumer) CasesClosedPoll() {
	tracer := otel.Tracer("cases_closed_poll")

	ctx := context.Background()
	log := slog.With(slog.String("op", "cases_closed_poll"))
	ctx = logger.SetLogger(ctx, log)

	ctx, cancel := signal.NotifyContext(ctx, os.Interrupt)
	defer cancel()

	rootCtx, rootSpan := tracer.Start(ctx, "azami.cases.closed.start")
	defer rootSpan.End()

	kafkaInsertCtx, kafkaInsertSpan := tracer.Start(rootCtx, "azami.cases.closed.commit")
	defer kafkaInsertSpan.End()
	for {
		fetches := c.KafkaClient.PollFetches(ctx)
		if fetches.Err() != nil {
			if ctx.Err() != nil {
				log.Info("Successfully closed Kafka poll for cases.closed")
				return
			}

			err := failure.Wrap("azami.kafka.cases.closed.record.fetch", fetches.Err())
			errlog.Internal(ctx, nil, "cases_closed_fetch_records", failure.InternalGeneralError, err)
			continue
		}

		fetches.EachRecord(func(record *kgo.Record) {
			recCtx, recSpan := tracer.Start(ctx, "azami.cases.closed.process")
			defer recSpan.End()

			var casesClosed mikov1.CasesClosed
			if err := proto.Unmarshal(record.Value, &casesClosed); err != nil {
				err = failure.Wrap("azami.json.cases.closed.record.unmarshal", err)
				errlog.General(recCtx, nil, "cases_closed_record_unmarshal", failure.InternalGeneralError, err)
				// If proto fails, it means that the record is malformed - so we commit
				_ = c.KafkaClient.CommitRecords(recCtx, record)
				return
			}

			miko := casesClosed.MikoDecision
			yaotose := casesClosed.YaotoseDecision
			if miko == nil || yaotose == nil {
				err := failure.Wrap("azami.kafka.cases.closed.missing_payload", errors.New("nil miko or yaotose decision"))
				errlog.General(recCtx, nil, "cases_closed_missing_payload", failure.InternalGeneralError, err)
				_ = c.KafkaClient.CommitRecords(recCtx, record)
				return
			}

			rules := normalize.MatchRules(yaotose.Rules)
			if len(rules) == 0 {
				rules = append(rules, "NOT_DEFINED")
			}

			m := decMap[strings.TrimPrefix(miko.Decision.String(), "DECISION_ACTION_")]
			y := decMap[yaotose.Decision]

			finalDecision := decList[m]
			if y > m {
				finalDecision = decList[y]
			}

			cleanTypologies := make([]string, 0, len(miko.ScamTypology))
			for _, typ := range miko.ScamTypology {
				cleanTypologies = append(cleanTypologies, strings.TrimPrefix(typ.String(), "SCAM_TYPOLOGY_"))
			}

			kafkaPayload := &domain.AnalystCaseResponse{
				Status: "OPEN",
				General: domain.GeneralSection{
					CaseID:        miko.CaseId,
					AlertID:       miko.AlertId,
					TransactionID: miko.TransactionId,
					FinalDecision: finalDecision,
					Risk:          strings.TrimPrefix(miko.Risk.String(), "RISK_PRIORITY_"),
					DecidedAt:     "NOT_DECIDED",
				},
				Miko: domain.MikoSection{
					Decision:        strings.TrimPrefix(miko.Decision.String(), "DECISION_ACTION_"),
					ScamTypologies:  cleanTypologies,
					Confidence:      miko.Confidence,
					Explanation:     miko.ExplanationMessage,
					Evidence:        miko.ExtractedEvidence,
					Playbooks:       miko.SourceOfPlaybook,
					Recommendations: miko.RecommendationsForAnalyst,
					DecidedAt:       miko.DecidedAt.String(),
				},
				Yaotose: domain.YaotoseSection{
					Decision:       yaotose.Decision,
					TriggeredRules: rules,
					DecidedAt:      yaotose.DecidedAt.String(),
				},
			}

			kafkaPayloadByte, err := sonic.Marshal(&kafkaPayload)
			if err != nil {
				err = failure.Wrap("azami.json.record.value.marshal", err)
				errlog.Json(kafkaInsertCtx, nil, "record_value_marshal", err)
				return
			}

			err = c.Queries.InsertCasesClosed(kafkaInsertCtx, db.InsertCasesClosedParams{
				CaseID:        miko.CaseId,
				TenantID:      miko.TenantId,
				PayerIbanHash: miko.PayerIbanHash,
				PayeeIbanHash: miko.PayeeIbanHash,
				Payload:       kafkaPayloadByte,
				Status:        "PENDING",
			})
			// If database really failed, we return
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				err = failure.Wrap("azami.database.cases.closed.insert", err)
				errlog.Database(kafkaInsertCtx, nil, "cases_closed_record_insert", err)
				return
			}

			// Even though the stuff is record is inside Postgres, the fact that Kafka has it here, means it's not commited
			if err := c.KafkaClient.CommitRecords(kafkaInsertCtx, record); err != nil {
				err = failure.Wrap("azami.kafka.uncommited.record.commit", err)
				errlog.General(kafkaInsertCtx, nil, "uncommited_record_retry", failure.InternalGeneralError, err)
				return
			}

			// We commit it, even though it gets commited, we update it's value (for readability)
			if err := c.Queries.UpdateCasesClosed(kafkaInsertCtx, miko.CaseId); err != nil {
				err = failure.Wrap("azami.database.cases.closed.update", err)
				errlog.Database(kafkaInsertCtx, nil, "cases_closed_record_update", err)
				return
			}
		})
	}
}
