package casesclosed

import (
	"context"
	"pkg/testenv"
	"testing"

	"github.com/riverqueue/river"
)

func cc(t *testing.T) *Service {
	pool, _, _ := testenv.NewEnv(t)

	return NewService(pool)
}

func TestWork(t *testing.T) {
	test := []struct {
		Name          string
		ExpectedEmpty bool
		ExpectedError bool
	}{
		{
			Name:          "Successfully starting worker",
			ExpectedEmpty: false,
			ExpectedError: false,
		},
		{
			Name:          "Successfully passing without rows",
			ExpectedEmpty: true,
			ExpectedError: false,
		},
	}

	for _, tt := range test {
		t.Run(tt.Name, func(t *testing.T) {
			s := cc(t)
			if tt.ExpectedError {
				worker := s.do()
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				err := worker.Work(ctx, &river.Job[CasesClosedArgs]{})
				if err == nil {
					t.Fatalf("expected error, got 'nil'")
				}
				return
			}

			if !tt.ExpectedError {
				if !tt.ExpectedEmpty {
					s.insertCasesClosed(t, "gyahahaha")
				}

				worker := s.do()
				err := worker.Work(context.Background(), &river.Job[CasesClosedArgs]{})
				if err != nil {
					t.Fatalf("expected 'nil', got %v", err)
				}
			}
		})
	}
}
