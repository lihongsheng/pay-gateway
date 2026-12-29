package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/lihongsheng/pay-gateway/plugin/risk/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/risk/repo"
	"github.com/lihongsheng/pay-gateway/shared/rules"
	"strings"
	"sync"
	"unicode/utf8"
)

type Service struct {
	Store repo.Store
	Data  rules.RiskData
	mu    sync.Mutex
	cache map[string]*riskProgram
}

func (s *Service) program(p entity.Policy) (*riskProgram, error) {
	key := fmt.Sprintf("risk-%d-v%d", p.ID, p.Version)
	// 编辑时策略版本可能尚未递增，将定义内容纳入缓存键，避免校验时复用旧规则。
	cacheKey := key + ":" + string(p.Definition)
	s.mu.Lock()
	defer s.mu.Unlock()
	if pr := s.cache[cacheKey]; pr != nil {
		return pr, nil
	}
	var d rules.Definition
	if json.Unmarshal(p.Definition, &d) != nil || d.Scene != "risk" || strings.TrimSpace(d.Action.Reason) == "" {
		return nil, errors.New("风控规则或原因无效")
	}
	compiled, err := rules.Engines().Compile(key, p.Definition)
	if err != nil {
		return nil, err
	}
	pr := &riskProgram{Program: compiled, action: d.Action, needsCount: requiresCount(d.Rules)}
	// 新建前的校验没有持久化 ID，不缓存。缓存达到上限时整体重建。
	if p.ID != 0 {
		if len(s.cache) >= 256 || s.cache == nil {
			s.cache = make(map[string]*riskProgram)
		}
		s.cache[cacheKey] = pr
	}
	return pr, nil
}

func (s *Service) Save(ctx context.Context, p entity.Policy) error {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" || utf8.RuneCountInString(p.Name) > 120 || p.App == "" || p.Merchant == "" {
		return errors.New("请填写规则名称并选择应用")
	}
	if _, err := s.program(p); err != nil {
		return errors.New("请检查引擎、条件、取值和处理动作")
	}
	apps, err := s.Data.Applications(ctx)
	if err != nil {
		return err
	}
	for _, a := range apps {
		if a.Merchant == p.Merchant && a.App == p.App {
			return s.Store.Save(ctx, p)
		}
	}
	return errors.New("商户与应用不匹配")
}
func (s *Service) Toggle(ctx context.Context, id, version uint, enabled bool) error {
	// 启用前重新编译目标版本。停用不依赖编译，以便撤下已损坏的规则。
	if enabled {
		rows, err := s.Store.List(ctx, "", "")
		if err != nil {
			return err
		}
		for _, p := range rows {
			if p.ID == id && p.Version == version {
				if _, err = s.program(p); err != nil {
					return err
				}
				return s.Store.Toggle(ctx, id, version, true)
			}
		}
		return errors.New("规则已变更")
	}
	return s.Store.Toggle(ctx, id, version, false)
}

func (s *Service) Check(ctx context.Context, q rules.RiskRequest) (rules.Decision, error) {
	fail := func(err error) (rules.Decision, error) {
		return rules.Decision{Status: rules.Failed, ErrorCode: "risk_check_failed"}, err
	}
	if q.Merchant == "" || q.App == "" || q.OrderNo == "" || q.AmountMinor <= 0 || q.At.IsZero() {
		return fail(errors.New("无效订单"))
	}
	existing, err := s.Store.Lookup(ctx, q)
	if err != nil {
		return fail(err)
	}
	// 同一订单号的重试必须与复核快照一致，避免把旧结论套用到已改变的交易。
	if existing != nil && !existing.SameOrder(q) {
		return fail(errors.New("复核订单不一致"))
	}
	// 人工驳回和规则拒绝都直接生效。已批准的订单仍要检查当前规则。
	if existing != nil && (existing.Status == entity.CaseStatusRejected || existing.Status == entity.CaseStatusDenied) {
		return caseDecision(existing), nil
	}
	rows, err := s.Store.List(ctx, q.Merchant, q.App)
	if err != nil {
		return fail(err)
	}
	programs := make([]*riskProgram, 0, len(rows))
	needCount := false
	for _, p := range rows {
		if !p.Enabled || p.Merchant != q.Merchant || p.App != q.App {
			return fail(errors.New("风控规则范围错误"))
		}
		pr, err := s.program(p)
		if err != nil {
			return fail(err)
		}
		programs = append(programs, pr)
		needCount = needCount || pr.needsCount
	}
	facts := riskInput(q)
	// 同一次决策只查询一次失败次数，让所有依赖该指标的规则共享同一个值。
	if needCount {
		count, err := s.Data.FailedOrders(ctx, q)
		if err != nil {
			return fail(err)
		}
		facts.Int("risk.failed_10m", count)
	}
	d, err := riskDecision(ctx, programs, facts)
	if err != nil || d.Status == rules.Unknown {
		return d, err
	}
	if d.Status == rules.Hit {
		status := entity.CaseStatusPending
		if d.Action.Type == rules.RiskActionDeny {
			status = entity.CaseStatusDenied
		}
		// 新命中的复核规则需要重新建单，拒绝动作优先于历史批准结果。
		if existing == nil || status == entity.CaseStatusDenied || !existing.Covers(d) {
			var previousID uint
			if existing != nil {
				previousID = existing.ID
			}
			existing, err = s.Store.Record(ctx, entity.Case{PreviousID: previousID, Merchant: q.Merchant, App: q.App, OrderNo: q.OrderNo, AmountMinor: q.AmountMinor, Currency: q.Currency, Country: q.Country, Device: q.Device, Status: status, Reason: d.Action.Reason, Decision: d})
			if err != nil {
				return fail(err)
			}
			if existing == nil || !existing.SameOrder(q) {
				return fail(errors.New("风控记录冲突"))
			}
		}
		if status == entity.CaseStatusDenied {
			return d, nil
		}
		// 并发写入后返回的记录可能仍是旧批准，必须再次确认覆盖本次命中项。
		if existing.Status == entity.CaseStatusApproved && !existing.Covers(d) {
			return fail(errors.New("待重新复核"))
		}
	}
	if existing != nil {
		return caseDecision(existing), nil
	}
	return d, nil
}
func caseDecision(c *entity.Case) rules.Decision {
	d := c.Decision
	action := rules.RiskActionDeny
	switch c.Status {
	case entity.CaseStatusPending:
		action = rules.RiskActionReview
	case entity.CaseStatusApproved:
		action = rules.RiskActionApproved
	}
	d.Status = rules.Hit
	d.Action = &rules.Action{Type: action, Reason: c.Reason}
	return d
}
