package rules

import (
	"errors"
	"math"
	"strings"

	"github.com/expr-lang/expr"
	"github.com/expr-lang/expr/ast"
	"github.com/expr-lang/expr/parser"
	"github.com/expr-lang/expr/vm"
)

// ScoreProgram is a numeric, side-effect-free subset of Expr. The caller supplies factor names.
type ScoreProgram struct{ program *vm.Program }

func CompileScore(source string, factors map[string]float64) (*ScoreProgram, error) {
	if len(source) > 512 || strings.TrimSpace(source) == "" {
		return nil, errors.New("评分公式长度应为 1 到 512 字节")
	}
	tree, err := parser.Parse(source)
	if err != nil {
		return nil, err
	}
	var valid func(ast.Node) bool
	valid = func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.IdentifierNode:
			_, ok := factors[n.Value]
			return ok
		case *ast.IntegerNode, *ast.FloatNode:
			return true
		case *ast.UnaryNode:
			return (n.Operator == "-" || n.Operator == "+") && valid(n.Node)
		case *ast.BinaryNode:
			return (n.Operator == "+" || n.Operator == "-" || n.Operator == "*" || n.Operator == "/") && valid(n.Left) && valid(n.Right)
		case *ast.CallNode:
			id, ok := n.Callee.(*ast.IdentifierNode)
			return ok && id.Value == "clamp" && len(n.Arguments) == 3 && valid(n.Arguments[0]) && valid(n.Arguments[1]) && valid(n.Arguments[2])
		}
		return false
	}
	if !valid(tree.Node) {
		return nil, errors.New("评分公式仅允许已注册指标、四则运算和 clamp")
	}
	p, err := expr.Compile(source, expr.Env(factors), expr.DisableAllBuiltins(), expr.MaxNodes(128), expr.AsFloat64(), expr.Function("clamp", func(params ...any) (any, error) {
		var v [3]float64
		for i, a := range params {
			switch x := a.(type) {
			case int:
				v[i] = float64(x)
			case float64:
				v[i] = x
			default:
				return nil, errors.New("无效的评分参数")
			}
			if math.IsInf(v[i], 0) || math.IsNaN(v[i]) {
				return nil, errors.New("评分参数必须为有限数值")
			}
		}
		if v[1] > v[2] {
			return nil, errors.New("无效的评分范围")
		}
		return max(v[1], min(v[2], v[0])), nil
	}, new(func(float64, float64, float64) float64)))
	if err != nil {
		return nil, err
	}
	return &ScoreProgram{p}, nil
}

func (p *ScoreProgram) Run(factors map[string]float64) (float64, error) {
	out, err := expr.Run(p.program, factors)
	if err != nil {
		return 0, err
	}
	value, ok := out.(float64)
	if !ok || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, errors.New("评分结果无效")
	}
	return value, nil
}
