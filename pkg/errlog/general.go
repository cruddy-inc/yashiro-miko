package errlog

import (
	"context"
	"net/http"
	"pkg/failure"
	"pkg/observability"
	"strings"

	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

func General(ctx context.Context, w http.ResponseWriter, subject string, kind failure.KindType, err error) bool {
	span := trace.SpanFromContext(ctx)
	subjectMsg := strings.ReplaceAll(subject, "_", " ")
	logger := observability.GetLogger(ctx)
	switch kind {
	case failure.GeneralError:
		logger.WarnContext(ctx,
			subjectMsg+" request failed",
			"err", err,
			"code", subject+"_failed",
		)
		failure.Response(w, failure.GeneralError)
	case failure.InternalGeneralError:
		span.RecordError(err)
		span.SetStatus(codes.Error, subjectMsg+" ended as unexpected internal error")
		logger.ErrorContext(ctx,
			subjectMsg+" ended as unexpected internal error",
			"err", err,
			"code", subject+"_failed",
		)
		failure.Response(w, failure.InternalGeneralError)
		return true
	}
	return false
}
