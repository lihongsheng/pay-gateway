package rules

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/hyperjumptech/grule-rule-engine/ast"
	"github.com/hyperjumptech/grule-rule-engine/builder"
	"github.com/hyperjumptech/grule-rule-engine/engine"
	"github.com/hyperjumptech/grule-rule-engine/pkg"
	"sync"
)

// Only fixed predicates are compiled. Neither merchant values nor identifiers become GRL.
type gruleInput struct {
	operands
	Matched bool
}

var gruleBlueprints sync.Map

func compileGrule(n Node) (Predicate, error) {
	op, ok := operators[n.Operator]
	if !ok {
		return nil, errors.New("unsupported Grule operator")
	}
	load, _ := gruleBlueprints.LoadOrStore(op.method, sync.OnceValues(func() (lib *ast.KnowledgeLibrary, err error) {
		defer func() {
			if recover() != nil {
				lib = nil
				err = errors.New("Grule compilation failed")
			}
		}()
		source, err := gruleSource(map[string]any{"call": []string{"Fns." + op.method, "Input.Current", "Input.Args"}})
		if err != nil {
			return nil, err
		}
		return buildGrule(source)
	}))
	lib, err := load.(func() (*ast.KnowledgeLibrary, error))()
	if err != nil {
		return nil, err
	}
	return bind(n, func(ctx context.Context, v operands) (ok bool, err error) {
		input := &gruleInput{operands: v}
		err = runGrule(ctx, lib, input)
		return input.Matched, err
	})
}

func gruleSource(when any) (string, error) {
	b, err := json.Marshal(map[string]any{
		"name": "MatchRule", "when": when,
		"then": []any{
			map[string]any{"set": []any{"Input.Matched", true}},
			map[string]any{"call": []any{"Retract", map[string]string{"const": "MatchRule"}}},
		},
	})
	return string(b), err
}

func buildGrule(source string) (*ast.KnowledgeLibrary, error) {
	lib := ast.NewKnowledgeLibrary()
	resource, err := pkg.NewJSONResourceFromResource(pkg.NewBytesResource([]byte(source)))
	if err != nil {
		return nil, err
	}
	err = builder.NewRuleBuilder(lib).BuildRuleFromResource("predicate", "v1", resource)
	return lib, err
}

func runGrule(ctx context.Context, lib *ast.KnowledgeLibrary, input any) (err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("Grule evaluation failed")
		}
	}()
	kb, err := lib.NewKnowledgeBaseInstance("predicate", "v1")
	if err != nil {
		return err
	}
	data := ast.NewDataContext()
	if err = data.Add("Fns", &Functions{}); err != nil {
		return err
	}
	if err = data.Add("Input", input); err != nil {
		return err
	}
	runner := engine.GruleEngine{MaxCycle: 2, ReturnErrOnFailedRuleEvaluation: true}
	return runner.ExecuteWithContext(ctx, data, kb)
}
