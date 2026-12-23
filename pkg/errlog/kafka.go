package errlog

import (
	"context"
	"errors"
	"net/http"
	"pkg/failure"
	"pkg/observability"

	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

func Kafka(ctx context.Context, w http.ResponseWriter, subject string, err error) bool {
	logger := observability.GetLogger(ctx)
	span := trace.SpanFromContext(ctx)

	errDataLoss, isDataLoss := errors.AsType[*kgo.ErrDataLoss](err)
	errDecompressTooLarge, isDecompressTooLarge := errors.AsType[*kgo.ErrDecompressTooLarge](err)
	_, isFirstReadEOF := errors.AsType[*kgo.ErrFirstReadEOF](err)

	var code string
	var failed bool
	switch {
	case isDataLoss:
		code = subject + "_data_loss"
		failed = true
		logger.ErrorContext(ctx, "kafka data loss error",
			"err", err,
			"code", subject+"_data_loss",
			"topic", errDataLoss.Topic,
			"partition", errDataLoss.Partition,
		)
		failure.Response(w, "")
	case isDecompressTooLarge:
		code = subject + "_decompress_too_large"
		failed = true
		logger.ErrorContext(ctx, "kafka decompress too large error",
			"err", err,
			"code", subject+"_decompress_too_large",
			"topic", errDecompressTooLarge.Topic,
			"partition", errDecompressTooLarge.Partition,
		)
		failure.Response(w, "")
	case isFirstReadEOF:
		code = subject + "_first_read_eof"
		failed = true
		logger.ErrorContext(ctx, "kafka first read EOF error",
			"err", err,
			"code", subject+"_first_read_eof",
		)
		failure.Response(w, "")
	case errors.Is(err, kgo.ErrClientClosed):
		code = subject + "_client_closed"
		failed = true
		logger.ErrorContext(ctx, "kafka client closed error",
			"err", err,
			"code", subject+"_client_closed",
		)
		failure.Response(w, "")
	case errors.Is(err, kgo.ErrAborting):
		code = subject + "_aborting"
		failed = true
		logger.ErrorContext(ctx, "kafka aborting error",
			"err", err,
			"code", subject+"_aborting",
		)
		failure.Response(w, "")
	case errors.Is(err, kgo.ErrRecordRetries):
		code = subject + "_record_retries"
		failed = true
		logger.ErrorContext(ctx, "kafka record retries error",
			"err", err,
			"code", subject+"_record_retries",
		)
		failure.Response(w, "")
	default:
		code = subject + "_kafka_error"
		failed = true
		logger.ErrorContext(ctx, "kafka error",
			"err", err,
			"code", code,
		)
		failure.Response(w, "")
	}

	if failed {
		span.SetStatus(codes.Error, code)
		span.RecordError(err)
	}

	return failed
}
