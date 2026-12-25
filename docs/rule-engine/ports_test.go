package ruleexample

import (
	"context"
	"github.com/lihongsheng/pay-gateway/shared/rules"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestExamples(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	for _, scene := range []string{"routing", "risk"} {
		raw, err := os.ReadFile(filepath.Join(filepath.Dir(file), scene+".example.json"))
		if err != nil {
			t.Fatal(err)
		}
		result, err := Evaluate(context.Background(), "demo", raw, rules.InputCtx{})
		if err != nil || result.Scene != scene || result.Status != rules.Unknown {
			t.Fatal(result, err)
		}
	}
}
