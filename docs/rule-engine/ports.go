// Package ruleexample demonstrates the actual gateway contract.
package ruleexample

import (
	"context"
	"github.com/lihongsheng/pay-gateway/shared/rules"
)

func Evaluate(ctx context.Context, ruleNo string, definition []byte, facts rules.InputCtx) (rules.Result, error) {
	program, err := rules.Engines().Compile(ruleNo, definition)
	if err != nil {
		return rules.Result{RuleNo: ruleNo, Status: rules.Failed, ErrorCode: "invalid_definition"}, err
	}
	return program.Evaluate(ctx, facts)
}
