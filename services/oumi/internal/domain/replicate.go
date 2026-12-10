package domain

import (
	"oumi/internal/replicate"
	mikov1 "pkg/gen/miko/v1"

	"google.golang.org/protobuf/proto"
)

type Oumi struct {
	args string
	s    *replicate.Service
}

func NewOumi(args string, s *replicate.Service) *Oumi {
	return &Oumi{
		args: args,
		s:    s,
	}
}

type ScenarioFunc func() ([]byte, error)

func (o *Oumi) Run() ScenarioFunc {
	r := replicate.NewReplicate(o.s)

	replicateScenario := map[string]ScenarioFunc{
		"success":       r.Success,
		"blacklist":     r.Blacklist,
		"deformed-data": r.DeformedData,
	}

	return replicateScenario[o.args]
}

type Payload struct {
	args string
}

func (p *Oumi) GetPayload() ([]byte, error) {
	payloadHolder := map[string]*mikov1.CasesClosed{
		// "blacklist" is skipped since it doesn't even reach Kafka (same with "deformed-data" and "success")
		"accoount-takeover": {},
	}

	switch p.args {
	case "blacklist", "success", "deformed-data":
		return []byte{108, 111, 118, 101, 32, 121, 111, 117}, nil
	default:
		return proto.Marshal(payloadHolder[p.args])
	}
}
