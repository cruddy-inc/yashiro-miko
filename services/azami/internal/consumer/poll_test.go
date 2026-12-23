package consumer

import (
	"context"
	"testing"

	"github.com/twmb/franz-go/pkg/kgo"
)

// DONE WITH THE HELP OF AI:
func TestCasesClosedPollDistinguishesShutdownFromFetchFailure(t *testing.T) {
	client, err := kgo.NewClient()
	if err != nil {
		t.Fatal(err)
	}
	consumer := New(client, nil)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	failed, err := consumer.CasesClosedPoll(ctx)
	client.Close()
	if failed || err != nil {
		t.Fatalf("canceled poll returned failed=%v, err=%v", failed, err)
	}

	failed, err = consumer.CasesClosedPoll(t.Context())
	if !failed || err != nil {
		t.Fatalf("closed client should count a handled fetch failure, got failed=%v, err=%v", failed, err)
	}
}
