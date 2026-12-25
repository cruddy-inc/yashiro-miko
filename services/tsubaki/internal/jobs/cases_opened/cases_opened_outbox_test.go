package casesopened

import (
	"context"
	"pkg/testenv"
	"testing"

	"github.com/riverqueue/river"
)

func coo(t *testing.T) *Service {
	t.Helper()

	env, err := testenv.NewEnv()
	if err != nil {
		t.Fatalf("failed to create test environment: %v", err)
	}
	t.Cleanup(func() {
		if err := env.Close(); err != nil {
			t.Errorf("failed to close test environment: %v", err)
		}
	})

	return &Service{
		Pool:  env.Pool,
		Kafka: env.Kafka,
	}
}

func TestCasesOpenedOutbox(t *testing.T) {
	test := []struct {
		Name            string
		ExpectedEmpty   bool
		ExpectedFailure bool
	}{
		{
			Name:            "Successfully fetching pending cases",
			ExpectedEmpty:   false,
			ExpectedFailure: false,
		},
		{
			Name:            "Successfully passing without pending cases",
			ExpectedEmpty:   true,
			ExpectedFailure: false,
		},
		{
			Name:            "Failing due to database timeout",
			ExpectedEmpty:   true,
			ExpectedFailure: true,
		},
	}

	for _, tt := range test {
		t.Run(tt.Name, func(t *testing.T) {
			s := coo(t)
			ctx := context.Background()

			if tt.ExpectedFailure {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}

			if !tt.ExpectedEmpty {
				s.insertCasesOpened(t, "shioriOumiIsAFish")
			}

			worker := s.do()
			err := worker.Work(ctx, &river.Job[CasesOpenedOutboxArgs]{})

			if tt.ExpectedFailure {
				if err == nil {
					t.Fatalf("expected error, got 'nil'")
				}
				return
			}

			if err != nil {
				t.Fatalf("expected 'nil', got: %v", err)
			}
		})
	}
}
