package httpy

import (
	"pkg/testenv"
	"testing"
)

func TestMain(m *testing.M) {
	s := testenv.NewService(true, false, true, true)
	s.Main(m)
}
