package consumer

import (
	db "azami/internal/db/sqlc"

	"github.com/twmb/franz-go/pkg/kgo"
)

type Consumer struct {
	KafkaClient *kgo.Client
	Queries     *db.Queries
}

func New(kafkaClient *kgo.Client, queries *db.Queries) *Consumer {
	return &Consumer{
		KafkaClient: kafkaClient,
		Queries:     queries,
	}
}
