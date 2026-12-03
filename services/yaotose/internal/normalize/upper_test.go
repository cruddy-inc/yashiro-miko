package normalize

import "testing"

func TestUpper(t *testing.T) {
	test := []struct {
		Name           string
		Input          string
		ExpectedOutput string
	}{
		{
			Name:           "Successfully upper pure string",
			Input:          "I lOvE TsuBaKi FrOm WaTaTaBe",
			ExpectedOutput: "ILOVETSUBAKIFROMWATATABE",
		},
		{
			Name:           "Successfully upper int and string mix",
			Input:          "I l0v3 Ts8B4K1 Fr0M W4T4T4B3",
			ExpectedOutput: "ILVTSBKFRMWTTB",
		},
		{
			Name:           "Successfully remove non-letter characters",
			Input:          "123 !?",
			ExpectedOutput: "",
		},
	}

	for _, tt := range test {
		t.Run(tt.Name, func(t *testing.T) {
			if output := Upper(tt.Input); output != tt.ExpectedOutput {
				t.Fatalf("expected %q, got %q", tt.ExpectedOutput, output)
			}
		})
	}
}
