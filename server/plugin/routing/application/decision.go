package application

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"

	"github.com/lihongsheng/pay-gateway/plugin/routing/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/routing/dto"
	"github.com/lihongsheng/pay-gateway/plugin/routing/repo"
	"github.com/lihongsheng/pay-gateway/shared/rules"
)

// 编译和保存共用同一份条件与动作快照，确保落库内容与已校验的 DSL 一致。
func validateEngine(req *dto.RoutingRuleCreateRequest) (*entity.Rule, error) {
	if req.EngineVersion == "" {
		req.EngineVersion = "v1"
	}
	if req.SchemaVersion == 0 {
		req.SchemaVersion = 1
	}
	tree, treeErr := json.Marshal(req.Rules)
	then, thenErr := json.Marshal(req.Then)
	if err := errors.Join(treeErr, thenErr); err != nil {
		return nil, err
	}
	row := &entity.Rule{
		Engine: req.Engine, EngineVersion: req.EngineVersion, SchemaVersion: req.SchemaVersion,
		RuleJSON: string(tree), ThenJSON: string(then),
	}
	program, err := compileRule(row)
	if err != nil {
		return nil, err
	}
	row.RuleDSL = program.DSL()
	return row, nil
}

func compileRule(row *entity.Rule) (*routeProgram, error) {
	action := rules.Action{Type: "select_matches"}
	var then entity.ThenAction
	if err := json.Unmarshal([]byte(row.ThenJSON), &then); err != nil {
		return nil, err
	}
	if err := then.Validate(); err != nil {
		return nil, err
	}
	// 将指定账号转换为共享引擎动作，支付方式、渠道和调度策略留在路由插件处理。
	if len(then.Accounts) == 1 {
		action = rules.Action{Type: "require_account", AccountNo: then.Accounts[0]}
	} else if len(then.Accounts) > 1 {
		action = rules.Action{Type: "require_accounts", AccountNos: then.Accounts}
	}
	raw, err := json.Marshal(map[string]any{"scene": "routing", "engine": row.Engine, "engineVersion": row.EngineVersion, "schemaVersion": row.SchemaVersion, "rules": json.RawMessage(row.RuleJSON), "action": action})
	if err != nil {
		return nil, err
	}
	program, err := rules.Engines().Load(row.RuleNo, raw, row.RuleDSL)
	if err != nil {
		return nil, err
	}
	return newRouteProgram(program, action, then)
}

// Router 共享已编译的规则，每次请求单独构造输入和决策轨迹。
type Router struct {
	Source repo.ActiveRules
	mu     sync.RWMutex
	cache  map[entity.Rule]*routeProgram
}

func (r *Router) program(row *entity.Rule) (*routeProgram, error) {
	// 用完整规则值作为缓存键，同一编号下条件、动作或 DSL 变化都会重新编译。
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
		r.cache = make(map[entity.Rule]*routeProgram)
	}
	r.cache[*row] = p
	return p, nil
}

func (r *Router) Decide(ctx context.Context, q rules.RouteRequest) (rules.Decision, error) {
	d := rules.Decision{Status: rules.Miss, Results: []rules.Result{}}
	// 保留已评估的规则轨迹供排查，失败时清空可能被支付侧误用的账号和动作。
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
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	rows, err := r.Source.Active(ctx, q.Merchant, q.App)
	if err != nil {
		return fail(err)
	}
	// 命中和默认排序共用错误处理，保留各自的决策状态和匹配轨迹。
	rank := func(program *routeProgram, candidates []rules.Candidate) (rules.Decision, error) {
		accounts, scores, err := program.rank(q.Order, candidates, q.Dispatch)
		if err != nil {
			return fail(err)
		}
		d.Accounts, d.Scores = accounts, scores
		return d, nil
	}
	for _, row := range rows {
		if row == nil || row.MchNo != q.Merchant || row.AppNo != q.App {
			return fail(errors.New("路由范围不匹配"))
		}
		program, err := r.program(row)
		if err != nil {
			return fail(err)
		}
		var matches []rules.Candidate
		var action *rules.Action
		unknown := false
		// 每个账号的统计值不同，需要逐个代入同一订单条件，并记录各自的求值结果。
		for _, candidate := range q.Candidates {
			result, err := program.Evaluate(ctx, routeInput(q.Order, candidate))
			result.Candidate = candidate.Number
			if result.Status == rules.Hit {
				a := program.action
				a.AccountNos = slices.Clone(a.AccountNos)
				result.Action = &a
			}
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
			matches = append(matches, candidate)
		}
		// 首条有明确命中的规则决定候选集合，即使同一规则下有其他账号缺少数据。
		if len(matches) > 0 {
			d.Status = rules.Hit
			d.Action = action
			return rank(program, matches)
		}
		// 无命中且有缺失值时停止匹配。预览返回轨迹，实际支付返回错误，避免落入低优先级规则。
		if unknown {
			d.Status = rules.Unknown
			if q.Preview {
				return d, nil
			}
			d.ErrorCode = "missing_facts"
			return d, errors.New("路由条件数据不完整")
		}
	}
	// 所有规则均未命中时，用默认评分对支付侧提供的全部可用账号排序。
	return rank(&routeProgram{}, q.Candidates)
}
