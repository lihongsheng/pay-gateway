package application

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/lihongsheng/pay-gateway/plugin/routing/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/routing/dto"
	"github.com/lihongsheng/pay-gateway/plugin/routing/enum"
	"github.com/lihongsheng/pay-gateway/plugin/routing/repo"
	"github.com/lihongsheng/pay-gateway/shared/rules"
	"sync"
)

func validateEngine(req *dto.RoutingRuleCreateRequest) (string, error) {

	if req.EngineVersion == "" {
		req.EngineVersion = "v1"
	}
	if req.SchemaVersion == 0 {
		req.SchemaVersion = 1
	}
	tree, err := json.Marshal(req.Rules)
	if err != nil {
		return "", err
	}
	action := enum.RuleAttributeValue{}
	if req.RuleAttribute == "single_merchant" {
		action.Account = []string{req.Actions[0].PaypalAccountNo}
	}
	attr, err := json.Marshal(action)
	if err != nil {
		return "", err
	}
	program, err := compileRule(&entity.Rule{Engine: req.Engine, EngineVersion: req.EngineVersion, SchemaVersion: req.SchemaVersion, RuleAttribute: req.RuleAttribute, RuleAttributeValue: string(attr), RuleJSON: string(tree)})
	if err != nil {
		return "", err
	}
	return program.DSL(), nil
}
func compileRule(row *entity.Rule) (*rules.Program, error) {
	action := rules.Action{Type: "select_matches"}
	switch row.RuleAttribute {
	case "single_merchant":
		var attr enum.RuleAttributeValue
		if err := json.Unmarshal([]byte(row.RuleAttributeValue), &attr); err != nil || len(attr.Account) != 1 {
			return nil, errors.New("指定账号无效")
		}
		action = rules.Action{Type: "require_account", AccountNo: attr.Account[0]}
	case "multi_merchant":
	default:
		return nil, errors.New("规则属性无效")
	}
	raw, err := json.Marshal(map[string]any{"scene": "routing", "engine": row.Engine, "engineVersion": row.EngineVersion, "schemaVersion": row.SchemaVersion, "rules": json.RawMessage(row.RuleJSON), "action": action})
	if err != nil {
		return nil, err
	}
	return rules.Engines().Load(row.RuleNo, raw, row.RuleDSL)
}

// Router caches immutable programs by exact content, never by rule number alone.
type Router struct {
	Source repo.ActiveRules
	mu     sync.RWMutex
	cache  map[entity.Rule]*rules.Program
}

func (r *Router) program(row *entity.Rule) (*rules.Program, error) {
	r.mu.RLock()
	p := r.cache[*row]
	r.mu.RUnlock()
	if p != nil {
		return p, nil
	}
	p, err := compileRule(row)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cache == nil || len(r.cache) >= 512 {
		r.cache = make(map[entity.Rule]*rules.Program)
	}
	r.cache[*row] = p
	return p, nil
}

func (r *Router) Decide(ctx context.Context, q rules.RouteRequest) (rules.Decision, error) {
	d := rules.Decision{Status: rules.Miss, Results: []rules.Result{}}
	fail := func(err error) (rules.Decision, error) {
		d.Status = rules.Failed
		d.ErrorCode = "route_failed"
		d.Accounts = nil
		d.Action = nil
		return d, err
	}
	if q.Merchant == "" || q.App == "" || len(q.Candidates) == 0 {
		return fail(errors.New("缺少路由范围或候选账号"))
	}
	rows, err := r.Source.Active(ctx, q.Merchant, q.App)
	if err != nil {
		return fail(err)
	}
	for _, row := range rows {
		if row.MchNo != q.Merchant || row.AppNo != q.App {
			return fail(errors.New("路由范围不匹配"))
		}
		program, err := r.program(row)
		if err != nil {
			return fail(err)
		}
		var matches []string
		var action *rules.Action
		unknown := false
		for _, candidate := range q.Candidates {
			result, err := program.Evaluate(ctx, rules.Facts{At: q.At, Order: q.Order, Account: candidate})
			d.Results = append(d.Results, result)
			if err != nil {
				return fail(err)
			}
			if result.Status == rules.Unknown {
				unknown = true
				continue
			}
			if result.Status != rules.Hit {
				continue
			}
			action = result.Action
			if action.Type == "select_matches" || action.AccountNo == candidate.Number {
				matches = append(matches, candidate.Number)
			}
		}
		if action != nil && action.Type == "require_account" && len(matches) == 0 {
			return fail(errors.New("指定收单账号不可用"))
		}
		if len(matches) > 0 {
			d.Status = rules.Hit
			d.Action = action
			d.Accounts = matches
			return d, nil
		}
		if unknown {
			d.Status = rules.Unknown
			if q.Preview {
				return d, nil
			}
			d.ErrorCode = "missing_facts"
			return d, errors.New("路由条件数据不完整")
		}
	}
	return d, nil
}
