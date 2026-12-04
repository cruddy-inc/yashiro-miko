package currency

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"testing"
	"tsubaki/domain"

	"github.com/riverqueue/river"
)

type currencyStorer struct{}

type httpDoer struct {
	FailHTTP bool
	Body     []byte
}

func (h *httpDoer) Do(*http.Request) (*http.Response, error) {
	if h.FailHTTP {
		return nil, errors.New("request failed")
	}

	body := io.NopCloser(bytes.NewReader(h.Body))

	return &http.Response{
		StatusCode: http.StatusOK,
		Header: http.Header{
			"Content-Type": []string{"application/json"},
		},
		Body: body,
	}, nil
}

func (currencyStorer) Store(*domain.Currency) {}

func TestWork(t *testing.T) {
	body, err := os.ReadFile("testdata/frankfurter.json")
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name            string
		failHTTP        bool
		expectedFailure bool
	}{
		{
			name:            "successfully stores currency rates",
			failHTTP:        false,
			expectedFailure: false,
		},
		{
			name:            "returns an error when the HTTP request fails",
			failHTTP:        true,
			expectedFailure: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			worker := &CurrencyTrackWorker{
				HttpClient: &httpDoer{
					FailHTTP: tt.failHTTP,
					Body:     body,
				},
				Rates: currencyStorer{},
			}

			err := worker.Work(context.Background(), &river.Job[CurrencyTrackArgs]{})
			if tt.expectedFailure {
				if err == nil {
					t.Fatal("expected an error, got nil")
				}
				return
			}

			if err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
		})
	}
}
