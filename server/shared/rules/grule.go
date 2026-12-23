package rules

import (
	"context"
	"errors"
	"fmt"
	"github.com/hyperjumptech/grule-rule-engine/ast"
	"github.com/hyperjumptech/grule-rule-engine/builder"
	"github.com/hyperjumptech/grule-rule-engine/engine"
	"github.com/hyperjumptech/grule-rule-engine/pkg"
	"slices"
	"sync"
)

// Only fixed predicates are compiled. Neither merchant values nor identifiers become GRL.
type gruleInput struct {
	X, Y               int64
	Currency, Expected string
	Choices            []string
	Matched            bool
}

func (i *gruleInput) ContainsCurrency() bool { return slices.Contains(i.Choices, i.Currency) }

var gruleBlueprints sync.Map

func compileGrule(n Node) (Predicate, error) {
	condition := map[string]string{"equal": "Input.X == Input.Y", "not_equal": "Input.X != Input.Y", "less": "Input.X < Input.Y", "less_or_equal": "Input.X <= Input.Y", "greater": "Input.X > Input.Y", "greater_or_equal": "Input.X >= Input.Y"}[n.Operator]
	if n.ID == "currency" {
		condition = map[string]string{"equal": "Input.Currency == Input.Expected", "not_equal": "Input.Currency != Input.Expected", "in": "Input.ContainsCurrency()", "not_in": "Input.ContainsCurrency() == false"}[n.Operator]
	}
	if condition == "" {
		return nil, errors.New("unsupported Grule operator")
	}
	load, _ := gruleBlueprints.LoadOrStore(condition, sync.OnceValues(func() (lib *ast.KnowledgeLibrary, err error) {
		defer func() {
			if recover() != nil {
				lib = nil
				err = errors.New("Grule compilation failed")
			}
		}()
		lib = ast.NewKnowledgeLibrary()
		source := fmt.Sprintf(`rule MatchRule "predicate" { when %s then Input.Matched = true; Retract("MatchRule"); }`, condition)
		err = builder.NewRuleBuilder(lib).BuildRuleFromResource("predicate", "v1", pkg.NewBytesResource([]byte(source)))
		return
	}))
	lib, err := load.(func() (*ast.KnowledgeLibrary, error))()
	if err != nil {
		return nil, err
	}
	return bind(n, func(ctx context.Context, v operands) (ok bool, err error) {
		defer func() {
			if recover() != nil {
				ok = false
				err = errors.New("Grule evaluation failed")
			}
		}()
		kb, err := lib.NewKnowledgeBaseInstance("predicate", "v1")
		if err != nil {
			return false, err
		}
		input := &gruleInput{X: v.X, Y: v.Y, Currency: v.Currency, Expected: v.Expected, Choices: v.Choices}
		data := ast.NewDataContext()
		if err = data.Add("Input", input); err != nil {
			return false, err
		}
		runner := engine.GruleEngine{MaxCycle: 2, ReturnErrOnFailedRuleEvaluation: true}
		if err = runner.ExecuteWithContext(ctx, data, kb); err != nil {
			return false, err
		}
		return input.Matched, nil
	})
}
