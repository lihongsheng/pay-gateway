package rules

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/expr-lang/expr"
	"strings"
)

// A slot holds the typed parameters for one leaf. Merchant values stay out of executable code.
type routeSlot struct {
	read func(Facts) (InputValue, bool)
	args []InputValue
}
type routeInput struct {
	values  []InputValue
	slots   []routeSlot
	Matched bool
}

func (i *routeInput) Current(index int64) InputValue { return i.values[index] }
func (i *routeInput) Args(index int64) []InputValue  { return i.slots[index].args }

type routeBuilder struct {
	engine string
	slots  []routeSlot
}

func (b *routeBuilder) render(n Node) (any, error) {
	if n.Condition != "" {
		children := make([]any, 0, len(n.Rules))
		for _, child := range n.Rules {
			part, err := b.render(child)
			if err != nil {
				return nil, err
			}
			children = append(children, part)
		}
		if len(children) == 1 {
			return children[0], nil
		}
		if b.engine == "grule" {
			return map[string]any{strings.ToLower(n.Condition): children}, nil
		}
		parts := make([]string, len(children))
		for i, child := range children {
			parts[i] = child.(string)
		}
		return "(" + strings.Join(parts, " "+strings.ToLower(n.Condition)+" ") + ")", nil
	}
	spec, ok := fields[fieldID(n)]
	if !ok {
		return nil, errors.New("unsupported route field")
	}
	op, ok := operators[n.Operator]
	if !ok {
		return nil, errors.New("unsupported route operator")
	}
	args, err := decodeArgs(n.Value, spec.kind, op.list)
	if err != nil {
		return nil, err
	}
	i := len(b.slots)
	b.slots = append(b.slots, routeSlot{spec.read, args})
	if b.engine == "grule" {
		return map[string]any{"call": []any{"Fns." + op.method, map[string]any{"call": []any{"Input.Current", i}}, map[string]any{"call": []any{"Input.Args", i}}}}, nil
	}
	return fmt.Sprintf("Fns.%s(Input.Current(%d), Input.Args(%d))", op.method, i, i), nil
}

func (b *routeBuilder) source(n Node) (string, error) {
	if b.engine == "builtin" {
		raw, err := json.Marshal(n)
		return string(raw), err
	}
	when, err := b.render(n)
	if err != nil {
		return "", err
	}
	if b.engine == "grule" {
		return gruleSource(when)
	}
	if b.engine != "expr" {
		return "", errors.New("unsupported route engine")
	}
	return when.(string), nil
}

type routeEnv struct {
	Fns   *Functions
	Input *routeInput
}
type nativeRoute func(context.Context, *routeInput) (bool, error)

func loadNative(engine, source string) (nativeRoute, error) {
	switch engine {
	case "expr":
		program, err := expr.Compile(source, expr.Env(routeEnv{}), expr.AsBool())
		if err != nil {
			return nil, err
		}
		return func(ctx context.Context, i *routeInput) (bool, error) {
			out, err := expr.Run(program, routeEnv{&Functions{}, i})
			if err != nil {
				return false, err
			}
			return out.(bool), nil
		}, nil
	case "grule":
		lib, err := buildGrule(source)
		if err != nil {
			return nil, err
		}
		return func(ctx context.Context, i *routeInput) (bool, error) {
			err := runGrule(ctx, lib, i)
			return i.Matched, err
		}, nil
	}
	return nil, errors.New("unsupported route engine")
}

func compileRoute(d Definition, stored string) (string, Predicate, error) {
	b := routeBuilder{engine: d.Engine}
	expected, err := b.source(d.Rules)
	if err != nil {
		return "", nil, err
	}
	// Validate stored code against the whitelist on cache miss. Never execute arbitrary DSL.
	if stored == "" {
		stored = expected
	} else if stored != expected {
		return "", nil, errors.New("路由 DSL 与规则不一致，请重新保存")
	}
	tree := d.Rules
	if d.Engine == "builtin" {
		if err = json.Unmarshal([]byte(stored), &tree); err != nil {
			return "", nil, err
		}
	}
	fallback, err := (TreeEngine{Leaf: compileBuiltin}).Compile(tree)
	if err != nil || d.Engine == "builtin" {
		return stored, fallback, err
	}
	run, err := loadNative(d.Engine, stored)
	if err != nil {
		return "", nil, err
	}
	return stored, func(ctx context.Context, f Facts) (Status, []string, error) {
		i := &routeInput{slots: b.slots, values: make([]InputValue, len(b.slots))}
		for k, slot := range b.slots {
			value, known := slot.read(f)
			// Native booleans cannot represent Unknown. Retain short circuit and missing-field tracking.
			if !known {
				return fallback(ctx, f)
			}
			i.values[k] = value
		}
		hit, err := run(ctx, i)
		if err != nil {
			return Failed, nil, err
		}
		if hit {
			return Hit, nil, nil
		}
		return Miss, nil, nil
	}, nil
}
