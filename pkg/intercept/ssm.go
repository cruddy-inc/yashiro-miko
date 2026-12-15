package intercept

import (
	"context"
	"errors"
	"pkg/parameter"

	"github.com/aws/aws-sdk-go-v2/service/ssm"
)

type CurrentOperation interface {
	FetchParameter(ssmClient *ssm.Client, ctx context.Context, p parameter.ParamFetch) (string, error)
	FormatParameter(name string) string
	PutParameter(ssmClient *ssm.Client, ctx context.Context, params []parameter.ParamInsert) error
}

type CurrentOperationFunc struct {
	IsFailed          bool
	OnFetchParameter  func(ssmClient *ssm.Client, ctx context.Context, p parameter.ParamFetch) (string, error)
	OnFormatParameter func(name string) string
	OnPutParameter    func(ssmClient *ssm.Client, ctx context.Context, params []parameter.ParamInsert) error
}

func (f *CurrentOperationFunc) FetchParameter(ssmClient *ssm.Client, ctx context.Context, p parameter.ParamFetch) (string, error) {
	return f.OnFetchParameter(ssmClient, ctx, p)
}

func (f *CurrentOperationFunc) FormatParameter(name string) string {
	return f.OnFormatParameter(name)
}

func (f *CurrentOperationFunc) PutParameter(ssmClient *ssm.Client, ctx context.Context, params []parameter.ParamInsert) error {
	if f.IsFailed {
		return errors.New("boohoo, tried")
	}
	return f.OnPutParameter(ssmClient, ctx, params)
}
