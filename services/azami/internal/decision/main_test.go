package decision

import (
	"pkg/testenv"
	"testing"
)

func TestMain(m *testing.M) {
	s := testenv.NewService(true, false, true, false)
	s.Main(m)
}
