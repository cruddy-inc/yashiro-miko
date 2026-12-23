package currency

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"pkg/errlog"
	"pkg/failure"
	"pkg/intercept"
	"pkg/observability"
	"tsubaki/domain"

	"github.com/bytedance/sonic"
	"github.com/riverqueue/river"
	"go.opentelemetry.io/otel"
)

type CurrencyTrackWorker struct {
	river.WorkerDefaults[CurrencyTrackArgs]
	Metrics    *observability.Metrics
	HttpClient intercept.HttpDo
	Rates      intercept.Storer[domain.Currency]
}

type Currency string

const currency Currency = "AED,AUD,BDT,BGN,BWP,CAD,CHF,CLP,CNY,CRC,CZK,DKK,EGP,EUR,GBP,GEL,GHS,HKD,HUF,IDR,ILS,INR,JPY,KES,KRW,LKR,MAD,MXN,MYR,NGN,NOK,NPR,NZD,PHP,PKR,PLN,RON,SEK,SGD,THB,TRY,TZS,UAH,UGX,USD,UYU,VND,XOF,ZAR,ZMW"

func (c *CurrencyTrackWorker) Work(ctx context.Context, job *river.Job[CurrencyTrackArgs]) error {
	return c.Metrics.Run(ctx, c.work)
}

func (c *CurrencyTrackWorker) work(ctx context.Context) (bool, error) {
	tracer := otel.Tracer("tsubaki/internal/jobs/currency")

	log := slog.With(slog.String("op", "currency_tracker"))
	ctx = observability.SetLogger(ctx, log)

	rootCtx, rootSpan := tracer.Start(ctx, "currency.tracker.start")
	defer rootSpan.End()

	requestCtx, requestSpan := tracer.Start(rootCtx, "currency.request.process")
	defer requestSpan.End()
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("%s%s", "https://api.frankfurter.dev/v2/rates?base=EUR&quotes=", currency), nil)
	if err != nil {
		err = failure.Wrap("tsubaki.currency.tracker.request.create", err)
		return errlog.General(requestCtx, nil, "tracker_request_create", failure.InternalGeneralError, err), err
	}

	resp, err := c.HttpClient.Do(req)
	if err != nil {
		err = failure.Wrap("tsubaki.currency.tracker.request.send", err)
		return errlog.General(requestCtx, nil, "tracker_request_send", failure.InternalGeneralError, err), err
	}

	responseCtx, responseSpan := tracer.Start(rootCtx, "currency.rates.decode")
	defer responseSpan.End()
	var raw []domain.FrankfurterRate
	if err := sonic.ConfigDefault.NewDecoder(resp.Body).Decode(&raw); err != nil {
		err = failure.Wrap("tsubaki.currency.tracker.response.body.decode", err)
		return errlog.Json(responseCtx, nil, "tracker_response_body_decode", err), err
	}

	rates := make(map[string]float64, len(raw)+1)
	for _, item := range raw {
		rates[item.Quote] = item.Rate
	}

	c.Rates.Store(
		&domain.Currency{
			Rate:      rates,
			UpdatedAt: raw[0].Date,
		},
	)

	return false, nil
}
