// Whole utility: Poll cases.opened from Kafka
package consumer

import (
	db "azami/internal/db/sqlc"
	"azami/internal/domain"
	mikov1 "azami/internal/gen/miko/v1"
	"azami/internal/normalize"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"pkg/errlog"
	"pkg/failure"
	"pkg/logger"
	"strings"

	"github.com/bytedance/sonic"
	"github.com/jackc/pgx/v5"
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

func (c *Consumer) CasesClosedPoll() (err error) {
	tracer := otel.Tracer("azami/internal/consumer")

	ctx := context.Background()
	log := slog.With(slog.String("op", "cases_closed_poll"))
	ctx = logger.SetLogger(ctx, log)

	ctx, cancel := signal.NotifyContext(ctx, os.Interrupt)
	defer cancel()

	rootCtx, rootSpan := tracer.Start(ctx, "cases.closed.start")
	defer rootSpan.End()

	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("recovered from panic: %v", r)
		}
	}()

	kafkaInsertCtx, kafkaInsertSpan := tracer.Start(rootCtx, "cases.closed.commit")
	defer kafkaInsertSpan.End()

	for {
		fetches := c.KafkaClient.PollFetches(ctx)
		if fetches.Err() != nil {
			if ctx.Err() != nil {
				log.Info("Successfully closed Kafka poll for cases.closed")
				return nil
			}

			err = failure.Wrap("azami.kafka.cases.closed.record.fetch", fetches.Err())
			errlog.Kafka(ctx, nil, "cases_closed_record_fetch", err)
			continue
		}

		records := fetches.Records()
		for i := 0; i < len(records); i++ {
			record := records[i]

			var recordError error
			func() {
				recCtx, recSpan := tracer.Start(ctx, "cases.closed.record.process")
				defer recSpan.End()

				var casesClosed mikov1.CasesClosed
				if errUnmarshal := proto.Unmarshal(record.Value, &casesClosed); errUnmarshal != nil {
					errUnmarshal = failure.Wrap("azami.protobuf.cases.closed.record.unmarshal", errUnmarshal)
					errlog.Protobuf(recCtx, nil, "cases_closed_record_unmarshal", errUnmarshal)
					// If proto fails, it means that the record is malformed - so we commit
					_ = c.KafkaClient.CommitRecords(recCtx, record)
					return
				}

				miko := casesClosed.MikoDecision
				yaotose := casesClosed.YaotoseDecision
				if miko == nil || yaotose == nil {
					errService := failure.Wrap("azami.kafka.cases.closed.payload.missing", errors.New("nil miko or yaotose decision"))
					errlog.General(recCtx, nil, "cases_closed_missing_payload", failure.InternalGeneralError, errService)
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

				var kafkaPayloadByte []byte
				kafkaPayloadByte, recordError = sonic.Marshal(&kafkaPayload)
				if recordError != nil {
					recordError = failure.Wrap("azami.json.record.value.marshal", recordError)
					errlog.Json(kafkaInsertCtx, nil, "record_value_marshal", recordError)
					return
				}

				recordError = c.Queries.InsertCasesClosed(kafkaInsertCtx, db.InsertCasesClosedParams{
					CaseID:        miko.CaseId,
					TenantID:      miko.TenantId,
					PayerIbanHash: miko.PayerIbanHash,
					PayeeIbanHash: miko.PayeeIbanHash,
					Payload:       kafkaPayloadByte,
					Status:        "PENDING",
				})
				// If database really failed, we return
				if recordError != nil && !errors.Is(recordError, pgx.ErrNoRows) {
					recordError = failure.Wrap("azami.database.cases.closed.record.insert", recordError)
					errlog.Database(kafkaInsertCtx, nil, "cases_closed_record_insert", recordError)
					return
				}

				// Even though the stuff is record is inside Postgres, the fact that Kafka has it here, means it's not commited
				if recordError = c.KafkaClient.CommitRecords(kafkaInsertCtx, record); recordError != nil {
					recordError = failure.Wrap("azami.kafka.cases.closed.uncommitted.record.commit", recordError)
					errlog.Kafka(kafkaInsertCtx, nil, "cases_closed_uncommitted_record_commit", recordError)
					return
				}

				// We commit it, even though it gets commited, we update it's value (for readability)
				if recordError = c.Queries.UpdateCasesClosed(kafkaInsertCtx, miko.CaseId); recordError != nil {
					recordError = failure.Wrap("azami.database.cases.closed.record.update", recordError)
					errlog.Database(kafkaInsertCtx, nil, "cases_closed_record_update", recordError)
					return
				}
			}()

			if recordError != nil {
				err = recordError
				return err
			}
		}
	}
}
