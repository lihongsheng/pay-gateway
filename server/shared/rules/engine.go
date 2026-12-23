package rules

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

//go:embed rule.schema.json
var schemaJSON []byte

func Schema() json.RawMessage { return bytes.Clone(schemaJSON) }

var validator = sync.OnceValues(func() (*jsonschema.Schema, error) {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(schemaJSON))
	if err != nil {
		return nil, err
	}
	c := jsonschema.NewCompiler()
	const uri = "https://gateway.invalid/decision/v1"
	if err = c.AddResource(uri, doc); err != nil {
		return nil, err
	}
	return c.Compile(uri)
})

type Predicate func(context.Context, Facts) (Status, []string, error)
type Engine interface{ Compile(Node) (Predicate, error) }
type Registry map[EngineKey]Engine
type Program struct {
	dsl               string
	meta              Result
	action            Action
	evaluate          Predicate
	needsFailureCount bool
}

func (p *Program) DSL() string { return p.dsl }

func (r Registry) Compile(ruleNo string, raw []byte) (*Program, error) {
	return r.Load(ruleNo, raw, "")
}

func (r Registry) Load(ruleNo string, raw []byte, stored string) (*Program, error) {
	if len(raw) > 65536 {
		return nil, errors.New("规则超过 64 KiB")
	}
	var d Definition
	if err := json.Unmarshal(raw, &d); err != nil {
		return nil, err
	}
	count := 0
	if err := checkSize(d.Rules, 1, &count); err != nil {
		return nil, err
	}
	engine := r[EngineKey{d.Engine, d.EngineVersion}]
	if engine == nil {
		return nil, fmt.Errorf("未注册规则引擎 %s/%s", d.Engine, d.EngineVersion)
	}
	v, err := validator()
	if err != nil {
		return nil, err
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	if err = v.Validate(doc); err != nil {
		return nil, fmt.Errorf("规则不符合 Schema: %w", err)
	}
	var pred Predicate
	var source string
	if d.Scene == "routing" {
		source, pred, err = compileRoute(d, stored)
	} else {
		pred, err = engine.Compile(d.Rules)
	}
	if err != nil {
		return nil, err
	}
	return &Program{source, Result{RuleNo: ruleNo, Scene: d.Scene, Engine: d.Engine, EngineVersion: d.EngineVersion, SchemaVersion: d.SchemaVersion}, d.Action, pred, requiresCount(d.Rules)}, nil
}
func (p *Program) NeedsFailureCount() bool { return p.needsFailureCount }
func requiresCount(n Node) bool {
	if n.ID == "risk.failed_10m" {
		return true
	}
	for _, c := range n.Rules {
		if requiresCount(c) {
			return true
		}
	}
	return false
}
func checkSize(n Node, depth int, count *int) error {
	if n.Condition == "" {
		(*count)++
		if *count > 128 {
			return errors.New("规则条件超过 128 个")
		}
		return nil
	}
	if depth > 10 || len(n.Rules) > 32 {
		return errors.New("规则组超过深度或宽度限制")
	}
	for _, child := range n.Rules {
		if err := checkSize(child, depth+1, count); err != nil {
			return err
		}
	}
	return nil
}
func (p *Program) Evaluate(ctx context.Context, f Facts) (out Result, err error) {
	start := time.Now()
	out = p.meta
	if out.Scene == "routing" {
		out.Candidate = f.Account.Number
	}
	defer func() {
		out.DurationNS = time.Since(start).Nanoseconds()
		if err != nil {
			out.Status = Failed
			out.Action = nil
			out.ErrorCode = "execution_failed"
			if ctx.Err() != nil {
				out.ErrorCode = "cancelled"
			}
		}
	}()
	if err = ctx.Err(); err != nil {
		return
	}
	out.Status, out.Missing, err = p.evaluate(ctx, f)
	if err == nil {
		err = ctx.Err()
	}
	if err == nil && out.Status == Hit {
		action := p.action
		out.Action = &action
	}
	return
}

// RiskDecision evaluates all independent policies. Any execution failure invalidates the batch.
func RiskDecision(ctx context.Context, programs []*Program, f Facts) (Decision, error) {
	d := Decision{Status: Miss, Results: []Result{}}
	unknown := false
	for _, p := range programs {
		if p.meta.Scene != "risk" {
			return Decision{Status: Failed, ErrorCode: "invalid_scene"}, errors.New("expected risk policy")
		}
		result, err := p.Evaluate(ctx, f)
		d.Results = append(d.Results, result)
		if err != nil {
			d.Status = Failed
			d.ErrorCode = result.ErrorCode
			d.Action = nil
			return d, err
		}
		if result.Status == Unknown {
			unknown = true
			if d.Status == Miss {
				d.Status = Unknown
			}
		}
		if result.Status == Hit && (d.Action == nil || result.Action.Type == "deny") {
			d.Action = result.Action
			d.Status = Hit
		}
	}
	if unknown && (d.Action == nil || d.Action.Type != "deny") {
		d.Status = Unknown
		d.Action = nil
	}
	return d, nil
}

// TreeEngine centralizes three-valued logic. The adapter compiles each typed leaf.
type TreeEngine struct{ Leaf func(Node) (Predicate, error) }

func (e TreeEngine) Compile(n Node) (Predicate, error) {
	if n.Condition == "" {
		return e.Leaf(n)
	}
	children := make([]Predicate, 0, len(n.Rules))
	for _, c := range n.Rules {
		p, err := e.Compile(c)
		if err != nil {
			return nil, err
		}
		children = append(children, p)
	}
	decisive, otherwise := Miss, Hit
	if n.Condition == "OR" {
		decisive, otherwise = Hit, Miss
	}
	return func(ctx context.Context, f Facts) (Status, []string, error) {
		var missing []string
		for _, child := range children {
			s, fields, err := child(ctx, f)
			if err != nil {
				return Failed, nil, err
			}
			if s == decisive {
				return s, nil, nil
			}
			if s == Unknown {
				for _, field := range fields {
					if !slices.Contains(missing, field) {
						missing = append(missing, field)
					}
				}
			}
		}
		if len(missing) > 0 {
			return Unknown, missing, nil
		}
		return otherwise, nil, nil
	}, nil
}
