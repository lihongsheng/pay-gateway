package rules

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"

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

type Predicate func(context.Context, InputCtx) (Status, []string, error)
type compiler func(Node, string) (string, Predicate, error)
type Registry map[EngineKey]compiler

func Engines() Registry { return Registry{{"builtin", "v1"}: compileTree, {"expr", "v1"}: compileExpr} }

type Program struct {
	dsl      string
	meta     Result
	evaluate Predicate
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
	source, pred, err := engine(d.Rules, stored)
	if err != nil {
		return nil, err
	}
	return &Program{dsl: source, meta: Result{RuleNo: ruleNo, Scene: d.Scene, Engine: d.Engine, EngineVersion: d.EngineVersion, SchemaVersion: d.SchemaVersion}, evaluate: pred}, nil
}
func checkSize(n Node, depth int, count *int) error {
	if n.Condition == "" {
		(*count)++
		if *count > 128 {
			return errors.New("规则条件超过 128 个")
		}
		return nil
	}
	if depth > MaxDepth || len(n.Rules) > 32 {
		return errors.New("规则组超过深度或宽度限制")
	}
	for _, child := range n.Rules {
		if err := checkSize(child, depth+1, count); err != nil {
			return err
		}
	}
	return nil
}
func (p *Program) Evaluate(ctx context.Context, f InputCtx) (out Result, err error) {
	start := time.Now()
	out = p.meta

	defer func() {
		out.DurationNS = time.Since(start).Nanoseconds()
		if err != nil {
			out.Status = Failed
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

	return
}
