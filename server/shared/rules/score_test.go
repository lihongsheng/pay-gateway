package rules

import "testing"

func TestScoreRejectsInvalidResults(t *testing.T) {
	factors := map[string]float64{"requests": 0}
	for _, source := range []string{"100 / requests", "requests / requests", "clamp(1 / requests, 0, 10)", "clamp(requests, 5, 1)"} {
		program, err := CompileScore(source, factors)
		if err != nil {
			t.Fatal(source, err)
		}
		if v, err := program.Run(factors); err == nil {
			t.Errorf("%s returned %v", source, v)
		}
	}
}
