package reroll

import (
	"context"
	"errors"
	"pkg/parameter"
	"testing"
	"tsubaki/domain"

	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/riverqueue/river"
)

type reroll struct{}

func (reroll) CompareAndSwap(old *domain.Reroll, new *domain.Reroll) bool {
	return true
}
func (reroll) Load() *domain.Reroll {
	return nil
}
func (reroll) Store(re *domain.Reroll) {}

type parameters struct {
	Fail bool
}

func (parameters) FetchParameter(ssmClient *ssm.Client, ctx context.Context, p parameter.ParamFetch) (string, error) {
	return "", nil
}
func (p parameters) PutParameter(ssmClient *ssm.Client, ctx context.Context, params []parameter.ParamInsert) error {
	if p.Fail {
		return errors.New("unexpected error")
	}
	return nil
}
func (parameters) FormatParameter(name string) string {
	return name
}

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
				Secret:           reroll{},
				SSMClient:        &ssm.Client{},
				CurrentOperation: parameters{},
			}

			if tt.ExpectedFailure {
				worker.CurrentOperation = parameters{
					Fail: true,
				}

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
