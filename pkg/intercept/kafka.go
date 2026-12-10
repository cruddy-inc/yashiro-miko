package intercept

import (
	"context"

	"github.com/twmb/franz-go/pkg/kgo"
)

type KafkaSync interface {
	ProduceSync(ctx context.Context, rs ...*kgo.Record) kgo.ProduceResults
}

type KafkaFunc func(ctx context.Context, rs ...*kgo.Record) kgo.ProduceResults

func (f KafkaFunc) ProduceSync(ctx context.Context, rs ...*kgo.Record) kgo.ProduceResults {
	return f(ctx, rs...)
}
