package rules

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/expr-lang/expr"
)

func Engines() Registry {
	return Registry{
		{"grule", "v1"}:   TreeEngine{Leaf: compileGrule},
		{"builtin", "v1"}: TreeEngine{Leaf: compileBuiltin},
		{"expr", "v1"}:    TreeEngine{Leaf: compileExpr},
	}
}

// Only registered readers can turn facts into typed inputs.
type fieldSpec struct {
	kind ValueType
	read func(Facts) (InputValue, bool)
}

func field[T string | int64](read func(Facts) Optional[T]) fieldSpec {
	var zero T
	return fieldSpec{input(zero).Type, func(f Facts) (InputValue, bool) {
		x := read(f)
		return input(x.Value), x.Known
	}}
}

var fields = map[string]fieldSpec{
	"country":                field(func(f Facts) Optional[string] { return f.Order.Country }),
	"device":                 field(func(f Facts) Optional[string] { return f.Order.Device }),
	"payment_method":         field(func(f Facts) Optional[string] { return f.Order.PaymentMethod }),
	"currency":               field(func(f Facts) Optional[string] { return f.Order.Currency }),
	"order_amount_minor":     field(func(f Facts) Optional[int64] { return f.Order.AmountMinor }),
	"risk.failed_10m":        field(func(f Facts) Optional[int64] { return f.Risk.Failed10m }),
	"account.[].success_bps": field(func(f Facts) Optional[int64] { return Functions{}.RatioBPS(f.Account.DaySuccess, f.Account.DayOrder) }),
}

type operands struct {
	Current InputValue
	Args    []InputValue
	Fns     *Functions
}

func fieldID(n Node) string {
	id := n.ID
	if n.Fn == "ratio_bps" {
		id = "account.[].success_bps"
	}
	return id
}

func bind(n Node, compare func(context.Context, operands) (bool, error)) (Predicate, error) {
	id := fieldID(n)
	spec, ok := fields[id]
	if !ok {
		return nil, errors.New("unsupported field")
	}
	op, ok := operators[n.Operator]
	if !ok {
		return nil, errors.New("unsupported operator")
	}
	args, err := decodeArgs(n.Value, spec.kind, op.list)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, f Facts) (Status, []string, error) {
		current, known := spec.read(f)
		if !known {
			return Unknown, []string{id}, nil
		}
		hit, err := compare(ctx, operands{Current: current, Args: args, Fns: &Functions{}})
		if err != nil {
			return Failed, nil, err
		}
		if hit {
			return Hit, nil, nil
		}
		return Miss, nil, nil
	}, nil
}

func decodeArgs(raw json.RawMessage, kind ValueType, list bool) ([]InputValue, error) {
	items := []json.RawMessage{raw}
	if list {
		items = nil
		if err := json.Unmarshal(raw, &items); err != nil {
			return nil, err
		}
		if len(items) == 0 {
			return nil, errors.New("empty arguments")
		}
	}
	args := make([]InputValue, len(items))
	for i, item := range items {
		switch kind {
		case IntegerValue:
			var v *int64
			if json.Unmarshal(item, &v) != nil || v == nil {
				return nil, errors.New("expected integer")
			}
			args[i] = input(*v)
		case StringValue:
			var v *string
			if json.Unmarshal(item, &v) != nil || v == nil {
				return nil, errors.New("expected string")
			}
			args[i] = input(*v)
		default:
			return nil, fmt.Errorf("unsupported type %s", kind)
		}
	}
	return args, nil
}

func compileBuiltin(n Node) (Predicate, error) {
	op := operators[n.Operator]
	return bind(n, func(_ context.Context, v operands) (bool, error) { return op.run(v.Current, v.Args), nil })
}

func compileExpr(n Node) (Predicate, error) {
	op, ok := operators[n.Operator]
	if !ok {
		return nil, errors.New("unsupported operator")
	}
	program, err := expr.Compile("Fns."+op.method+"(Current, Args)", expr.Env(operands{}), expr.AsBool())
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
