package rules

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/expr-lang/expr"
)

func Engines() Registry {
	return Registry{
		{"grule", "v1"}:   TreeEngine{Leaf: compileGrule},
		{"builtin", "v1"}: TreeEngine{Leaf: compileBuiltin},
		{"expr", "v1"}:    TreeEngine{Leaf: compileExpr},
	}
}

// Only these scalar operands reach the VM. Customer values are never source code.
type operands struct {
	X, Y               int64
	Currency, Expected string
	Choices            []string
}

func bind(n Node, compare func(context.Context, operands) (bool, error)) (Predicate, error) {
	var constants operands
	var err error
	if n.ID == "currency" {
		if n.Operator == "in" || n.Operator == "not_in" {
			err = json.Unmarshal(n.Value, &constants.Choices)
		} else {
			err = json.Unmarshal(n.Value, &constants.Expected)
		}
	} else {
		err = json.Unmarshal(n.Value, &constants.Y)
	}
	if err != nil {
		return nil, err
	}
	field := n.ID
	if n.Fn == "ratio_bps" {
		field = "account.[].success_bps"
	}
	return func(ctx context.Context, f Facts) (Status, []string, error) {
		env := constants
		var x Optional[int64]
		switch field {
		case "currency":
			env.Currency = f.Order.Currency.Value
			x.Known = f.Order.Currency.Known
		case "order_amount_minor":
			x = f.Order.AmountMinor
		case "account.[].day_order":
			x = f.Account.DayOrder
		case "account.[].success_bps":
			x = Functions{}.RatioBPS(f.Account.DaySuccess, f.Account.DayOrder)
		case "risk.failed_10m":
			x = f.Risk.Failed10m
		default:
			return Failed, nil, errors.New("unsupported field")
		}
		if !x.Known {
			return Unknown, []string{field}, nil
		}
		env.X = x.Value
		ok, err := compare(ctx, env)
		if err != nil {
			return Failed, nil, err
		}
		if ok {
			return Hit, nil, nil
		}
		return Miss, nil, nil
	}, nil
}
func compileBuiltin(n Node) (Predicate, error) {
	return bind(n, func(_ context.Context, v operands) (bool, error) {
		switch n.Operator {
		case "in":
			return slices.Contains(v.Choices, v.Currency), nil
		case "not_in":
			return !slices.Contains(v.Choices, v.Currency), nil
		case "equal", "not_equal":
			equal := v.X == v.Y
			if n.ID == "currency" {
				equal = v.Currency == v.Expected
			}
			return equal == (n.Operator == "equal"), nil
		case "less":
			return v.X < v.Y, nil
		case "greater":
			return v.X > v.Y, nil
		case "less_or_equal":
			return v.X <= v.Y, nil
		case "greater_or_equal":
			return v.X >= v.Y, nil
		}
		return false, errors.New("unsupported operator")
	})
}
func compileExpr(n Node) (Predicate, error) {
	src := map[string]string{"equal": "X == Y", "not_equal": "X != Y", "less": "X < Y", "greater": "X > Y", "less_or_equal": "X <= Y", "greater_or_equal": "X >= Y"}[n.Operator]
	if n.ID == "currency" {
		src = map[string]string{"equal": "Currency == Expected", "not_equal": "Currency != Expected", "in": "Currency in Choices", "not_in": "!(Currency in Choices)"}[n.Operator]
	}
	program, err := expr.Compile(src, expr.Env(operands{}), expr.AsBool())
	if err != nil {
		return nil, err
	}
	return bind(n, func(_ context.Context, v operands) (bool, error) {
		out, err := expr.Run(program, v)
		if err != nil {
			return false, err
		}
		return out.(bool), nil
	})
}
