package errlog

import (
	"context"
	"errors"
	"net/http"
	"pkg/failure"
	"pkg/observability"

	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/protobuf/proto"
)

func Protobuf(ctx context.Context, w http.ResponseWriter, subject string, err error) bool {
	logger := observability.GetLogger(ctx)
	span := trace.SpanFromContext(ctx)

	var code string
	var failed bool
	switch {
	case errors.Is(err, proto.Error):
		logger.Error("invalid protobuf payload",
			"err", err,
			"code", subject+"_payload_error",
		)
		failure.Response(w, "")
	default:
		code = subject + "_protobuf_error"
		failed = true
		logger.ErrorContext(ctx, "protobuf error",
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
