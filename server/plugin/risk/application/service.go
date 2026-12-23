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
	cache map[string]*rules.Program
}

func (s *Service) program(p entity.Policy) (*rules.Program, error) {
	key := fmt.Sprintf("risk-%d-v%d", p.ID, p.Version)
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
	pr, err := rules.Engines().Compile(key, p.Definition)
	if err != nil {
		return nil, err
	}
	if p.ID != 0 {
		if len(s.cache) >= 256 || s.cache == nil {
			s.cache = make(map[string]*rules.Program)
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
	if existing != nil && !existing.SameOrder(q) {
		return fail(errors.New("复核订单不一致"))
	}
	if existing != nil && (existing.Status == "rejected" || existing.Status == "denied") {
		return caseDecision(existing), nil
	}
	rows, err := s.Store.List(ctx, q.Merchant, q.App)
	if err != nil {
		return fail(err)
	}
	programs := make([]*rules.Program, 0, len(rows))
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
		needCount = needCount || pr.NeedsFailureCount()
	}
	facts := rules.Facts{At: q.At, Order: rules.Order{Currency: rules.Text(q.Currency), Country: rules.Text(q.Country), Device: rules.Text(q.Device), AmountMinor: rules.Optional[int64]{Value: q.AmountMinor, Known: true}}}
	if needCount {
		count, err := s.Data.FailedOrders(ctx, q)
		if err != nil {
			return fail(err)
		}
		facts.Risk.Failed10m = rules.Optional[int64]{Known: true, Value: count}
	}
	d, err := rules.RiskDecision(ctx, programs, facts)
	if err != nil || d.Status == rules.Unknown {
		return d, err
	}
	if d.Status == rules.Hit {
		status := "pending"
		if d.Action.Type == "deny" {
			status = "denied"
		}
		if existing == nil || status == "denied" || !existing.Covers(d) {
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
		if status == "denied" {
			return d, nil
		}
		if existing.Status == "approved" && !existing.Covers(d) {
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
	action := "deny"
	switch c.Status {
	case "pending":
		action = "review"
	case "approved":
		action = "approved"
	}
	d.Status = rules.Hit
	d.Action = &rules.Action{Type: action, Reason: c.Reason}
	return d
}
