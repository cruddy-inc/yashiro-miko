package casesopened

import (
	"pkg/testenv"
	"testing"
)

func TestMain(m *testing.M) {
	s := testenv.NewService(true, false, false, true)
	s.Main(m)
}
