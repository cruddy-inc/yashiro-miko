// Whole utility: Poll cases.opened from Kafka
package consumer

import (
	db "azami/internal/db/sqlc"
	"azami/internal/normalize"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"pkg/errlog"
	"pkg/failure"
	azamiv1 "pkg/gen/azami/v1"
	mikov1 "pkg/gen/miko/v1"
	"pkg/logger"

	"github.com/jackc/pgx/v5"
	"go.opentelemetry.io/otel"
	"google.golang.org/protobuf/proto"
)

var (
	decMap = map[string]int{
		"DECISION_ACTION_UNSPECIFIED": 0,
		"ABSTAIN":                     1,
		"PASS":                        2,
		"STEP_UP":                     3,
		"HOLD":                        4,
		"BLOCK":                       5,
	}

	decList = []string{"UNSPECIFIED", "ABSTAIN", "PASS", "STEP_UP", "HOLD", "BLOCK"}
)

func (c *Consumer) CasesClosedPoll(ctx context.Context) (err error) {
	tracer := otel.Tracer("azami/internal/consumer")

	log := slog.With(slog.String("op", "cases_closed_poll"))
	ctx = logger.SetLogger(ctx, log)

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

				m := decMap[miko.Assessment.Decision.String()]
				y := decMap[yaotose.Decision]

				finalDecision := decList[m]
				if y > m {
					finalDecision = decList[y]
				}

				cleanScamTypology := make([]string, len(miko.Assessment.ScamTypology))
				for _, t := range miko.Assessment.ScamTypology {
					cleanScamTypology = append(cleanScamTypology, t.String())
				}

				kafkaPayload := &azamiv1.AnalystCaseResponse{
					Status: "OPEN",
					General: &azamiv1.GeneralSection{
						CaseId:        miko.CaseId,
						TenantId:      miko.TenantId,
						PayerIbanHash: miko.PayerIbanHash,
						PayeeIbanHash: miko.PayeeIbanHash,
						FinalDecision: finalDecision,
						Risk:          miko.Assessment.RiskPriority.String(),
						DecidedAt:     "NOT_DECIDED",
					},
					Miko: &azamiv1.MikoSection{
						Degraded: miko.Assessment.Degraded,
						Decision: miko.Assessment.Decision.String(),
						ModelInfo: &azamiv1.LLMInfo{
							Provider:      miko.ModelInfo.Provider,
							Model:         miko.ModelInfo.Model,
							ModelVersion:  miko.ModelInfo.ModelVersion,
							PromptVersion: miko.ModelInfo.PromptVersion,
						},
						ScamTypologies:     cleanScamTypology,
						FraudLikelihood:    miko.Assessment.Likelihood.String(),
						Explanation:        miko.ExplanationMessage,
						Evidence:           miko.ExtractedEvidence,
						Playbooks:          miko.SourceOfPlaybook,
						Recommendations:    miko.RecommendationsForAnalyst,
						DecidedAt:          miko.DecidedAt.String(),
						ProcessingDuration: miko.ProcessingDuration,
					},
					Yaotose: &azamiv1.YaotoseSection{
						Decision:        yaotose.Decision,
						TriggeredRules:  rules,
						AmountEuroMinor: yaotose.AmountEuroMinor,
						DecidedAt:       yaotose.DecidedAt.String(),
					},
				}

				var kafkaPayloadByte []byte
				kafkaPayloadByte, recordError = proto.Marshal(kafkaPayload)
				if recordError != nil {
					recordError = failure.Wrap("azami.protobuf.record.value.marshal", recordError)
					errlog.Protobuf(kafkaInsertCtx, nil, "record_value_marshal", recordError)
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
