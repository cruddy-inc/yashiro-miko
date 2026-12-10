package reroll

import (
	"context"
	"pkg/intercept"
	"pkg/parameter"
	"testing"
	"tsubaki/domain"

	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/riverqueue/river"
)

func TestKeyReroll(t *testing.T) {
	ctx := context.Background()

	test := []struct {
		Name            string
		ExpectedFailure bool
	}{
		{
			Name:            "Successfully reroll the key",
			ExpectedFailure: false,
		},
		{
			Name:            "Fail due to PutParameter error",
			ExpectedFailure: true,
		},
	}

	for _, tt := range test {
		t.Run(tt.Name, func(t *testing.T) {
			worker := &KeyRerollWorker{
				Secret: intercept.StoreLoaderFunc[domain.Reroll]{
					OnLoad: func() *domain.Reroll {
						return nil
					},
					OnStore: func(a *domain.Reroll) {},
					OnCompareAndSwap: func(old, new *domain.Reroll) bool {
						return true
					},
				},
				SSMClient: &ssm.Client{},
				CurrentOperation: &intercept.CurrentOperationFunc{
					IsFailed: tt.ExpectedFailure,
					OnFetchParameter: func(ssmClient *ssm.Client, ctx context.Context, p parameter.ParamFetch) (string, error) {
						return "", nil
					},
					OnFormatParameter: func(name string) string {
						return name
					},
					OnPutParameter: func(ssmClient *ssm.Client, ctx context.Context, params []parameter.ParamInsert) error {
						return nil
					},
				},
			}

			if tt.ExpectedFailure {
				err := worker.Work(ctx, &river.Job[KeyRerollArgs]{})
				if err == nil {
					t.Fatal("expected error, got 'nil'")
				}
				return
			}

			err := worker.Work(ctx, &river.Job[KeyRerollArgs]{})
			if err != nil {
				t.Fatalf("expected 'nil', got %v", err)
			}
		})
	}
}
