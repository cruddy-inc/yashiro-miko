package client

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"pkg/failure"
	"time"

	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials/stscreds"
	"github.com/aws/aws-sdk-go-v2/service/sts"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/sasl/aws"
)

type KafkaClient struct {
	KafkaAddr   string
	KafkaIAMARN string
}

func NewKafkaClient(kafkaAddr string, kafkaIAMARN string) *KafkaClient {
	return &KafkaClient{
		KafkaAddr:   kafkaAddr,
		KafkaIAMARN: kafkaIAMARN,
	}
}


// FIND DOCUMENTATION: https://medium.com/@natchanonw281137/kafka-configuration-with-aws-msk-iam-using-franz-go-bb4c1a8b4cc4
func (k *KafkaClient) NewKafkaClient(ctx context.Context, addOpt ...kgo.Opt) (*kgo.Client, error) {
	tlsDialer := &tls.Dialer{
		NetDialer: &net.Dialer{Timeout: 15 * time.Second},
	}
	opts := []kgo.Opt{
		kgo.SeedBrokers(k.KafkaAddr),
		kgo.Dialer(tlsDialer.DialContext),
		
	}

	if len(addOpt) > 0 {
		opts = append(opts, addOpt...)
	}

	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		err = failure.Wrap("yaotose.aws.config.load", err)
		return nil, fmt.Errorf("failed to load AWS config: %w", err)
	}

	client := sts.NewFromConfig(cfg)
	appCreds := stscreds.NewAssumeRoleProvider(client, k.KafkaIAMARN)

	opts = append(opts, kgo.SASL(aws.ManagedStreamingIAM(func(ctx context.Context) (aws.Auth, error) {
		credentials, err := appCreds.Retrieve(ctx)
		if err != nil {
			err = failure.Wrap("yaotose.aws.sts.credentials.retrieve", err)
			return aws.Auth{}, fmt.Errorf("failed to retrieve AWS credentials: %w", err)
		}
		return aws.Auth{
			AccessKey:    credentials.AccessKeyID,
			SecretKey:    credentials.SecretAccessKey,
			SessionToken: credentials.SessionToken,
		}, nil
	})))
	return kgo.NewClient(opts...)
}
