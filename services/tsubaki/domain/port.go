package domain

import (
	"context"
	"net/http"
	"pkg/parameter"

	"github.com/aws/aws-sdk-go-v2/service/ssm"
)

type HttpDo interface {
	Do(req *http.Request) (*http.Response, error)
}

type CurrencyStorer interface {
	Store(curr *Currency)
}

type RerollStorer interface {
	CompareAndSwap(old *Reroll, new *Reroll) bool
	Load() *Reroll
	Store(re *Reroll)
}

type CurrentOperation interface {
	FetchParameter(ssmClient *ssm.Client, ctx context.Context, p parameter.ParamFetch) (string, error)
	FormatParameter(name string) string
	PutParameter(ssmClient *ssm.Client, ctx context.Context, params []parameter.ParamInsert) error
}
