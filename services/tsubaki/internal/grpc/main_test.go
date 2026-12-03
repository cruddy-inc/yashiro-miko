package grpc

import (
	"pkg/testenv"
	"testing"
)

func TestMain(m *testing.M) {
	testenv.NewService(true, false, false, false).Main(m)
}
