package rules

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/expr-lang/expr"
)

// Both engines bind constants once. Only registered operators and slot numbers enter Expr.
type slot struct {
	key  string
	args []InputValue
	op   operatorSpec
}

func bind(n Node) (slot, error) {
	key := n.ID
	if n.Fn != "" {
		key = n.Fn
	}
	op, ok := operators[n.Operator]
	if !ok || key == "" {
		return slot{}, errors.New("invalid predicate")
	}
	items := []json.RawMessage{n.Value}
	if op.list {
		items = nil
		if err := json.Unmarshal(n.Value, &items); err != nil {
			return slot{}, err
		}
	}
	if len(items) == 0 {
		return slot{}, errors.New("empty arguments")
	}
	args := make([]InputValue, len(items))
	for i, item := range items {
		if len(item) > 0 && item[0] == '"' {
			var v string
			if err := json.Unmarshal(item, &v); err != nil {
				return slot{}, err
			}
			args[i] = input(v)
		} else {
			var v *int64
			if err := json.Unmarshal(item, &v); err != nil || v == nil {
				return slot{}, errors.New("expected integer")
			}
			args[i] = input(*v)
		}
		if args[i].Type != args[0].Type {
			return slot{}, errors.New("mixed argument types")
		}
	}
	return slot{key, args, op}, nil
}

func (s slot) read(input InputCtx) (InputValue, bool, error) {
	v, known := input[s.key]
	if !known {
		return v, false, nil
	}
	_, str := v.Value.(string)
	_, num := v.Value.(int64)
	if v.Type != s.args[0].Type || !(str && v.Type == StringValue || num && v.Type == IntegerValue) {
		return v, false, fmt.Errorf("invalid input type for %s", s.key)
	}
	return v, true, nil
}

func compileBuiltin(n Node) (Predicate, error) {
	s, err := bind(n)
	if err != nil {
		return nil, err
	}
	return func(_ context.Context, c InputCtx) (Status, []string, error) {
		v, known, err := s.read(c)
		if err != nil {
			return Failed, nil, err
		}
		if !known {
			return Unknown, []string{s.key}, nil
		}
		if s.op.run(v, s.args) {
			return Hit, nil, nil
		}
		return Miss, nil, nil
	}, nil
}

func compileTree(n Node, stored string) (string, Predicate, error) {
	raw, err := json.Marshal(n)
	if err != nil {
		return "", nil, err
	}
	if stored != "" && stored != string(raw) {
		return "", nil, errors.New("规则 DSL 与条件不一致，请重新保存")
	}
	p, err := (RuleEngine{}).compile(n)
	return string(raw), p, err
}

type expressionInput struct {
	slots  []slot
	values []InputValue
}

func (i *expressionInput) Current(index int64) InputValue { return i.values[index] }
func (i *expressionInput) Args(index int64) []InputValue  { return i.slots[index].args }

type env struct {
	Fns   *Functions
	Input *expressionInput
}

func render(n Node, slots *[]slot) (string, error) {
	if n.Condition == "" {
		s, err := bind(n)
		if err != nil {
			return "", err
		}
		i := len(*slots)
		*slots = append(*slots, s)
		return fmt.Sprintf("Fns.%s(Input.Current(%d), Input.Args(%d))", s.op.method, i, i), nil
	}
	parts := make([]string, len(n.Rules))
	for i, node := range n.Rules {
		part, err := render(node, slots)
		if err != nil {
			return "", err
		}
		parts[i] = part
	}
	if len(parts) == 1 {
		return parts[0], nil
	}
	return "(" + strings.Join(parts, " "+strings.ToLower(n.Condition)+" ") + ")", nil
}

func compileExpr(n Node, stored string) (string, Predicate, error) {
	var slots []slot
	source, err := render(n, &slots)
	if err != nil {
		return "", nil, err
	}
	if stored != "" && stored != source {
		return "", nil, errors.New("规则 DSL 与条件不一致，请重新保存")
	}
	program, err := expr.Compile(source, expr.Env(env{}), expr.AsBool(), expr.DisableAllBuiltins())
	if err != nil {
		return "", nil, err
	}
	partial, err := (RuleEngine{}).compile(n)
	if err != nil {
		return "", nil, err
	}
	return source, func(ctx context.Context, c InputCtx) (Status, []string, error) {
		i := expressionInput{slots: slots, values: make([]InputValue, len(slots))}
		for k, s := range slots {
			v, known, err := s.read(c)
			if err != nil {
				return Failed, nil, err
			}
			// Expr boolean expressions cannot represent Unknown.
			if !known {
				return partial(ctx, c)
			}
			i.values[k] = v
		}
		out, err := expr.Run(program, env{&Functions{}, &i})
		if err != nil {
			return Failed, nil, err
		}
		if out.(bool) {
			return Hit, nil, nil
		}
		return Miss, nil, nil
	}, nil
}
