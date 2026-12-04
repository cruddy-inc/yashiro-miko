package casesclosed

import (
	"pkg/testenv"
	"testing"
)

func TestMain(m *testing.M) {
	s := testenv.NewService(true, false, false, false)
	s.Main(m)
}
