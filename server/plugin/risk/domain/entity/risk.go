package entity

import (
	"encoding/json"
	"github.com/lihongsheng/pay-gateway/shared/rules"
	"time"
)

type Policy struct {
	ID         uint            `json:"id"`
	Name       string          `json:"name"`
	Merchant   string          `json:"merchant"`
	App        string          `json:"app"`
	Enabled    bool            `json:"enabled"`
	Version    uint            `json:"version"`
	Definition json.RawMessage `json:"definition" swaggertype:"object"`
}
type Case struct {
	PreviousID  uint           `json:"previousId,omitempty"`
	ID          uint           `json:"id"`
	Merchant    string         `json:"merchant"`
	App         string         `json:"app"`
	OrderNo     string         `json:"orderNo"`
	AmountMinor int64          `json:"amountMinor"`
	Currency    string         `json:"currency"`
	Country     string         `json:"country"`
	Device      string         `json:"device"`
	Status      string         `json:"status"`
	Reason      string         `json:"reason"`
	Decision    rules.Decision `json:"decision"`
	CreatedAt   time.Time      `json:"createdAt"`
	Reviewer    uint           `json:"reviewer"`
	ReviewedAt  *time.Time     `json:"reviewedAt"`
}

// SameOrder 同时核对订单归属、金额和风控维度，防止复核结果跨交易复用。
func (c Case) SameOrder(q rules.RiskRequest) bool {
	return c.App == q.App && c.Merchant == q.Merchant && c.OrderNo == q.OrderNo && c.AmountMinor == q.AmountMinor && c.Currency == q.Currency && c.Country == q.Country && c.Device == q.Device
}

// Covers 判断历史复核是否包含本次命中的全部规则版本。
// 规则编号包含版本，因此新增命中或版本变化都需要重新复核。
func (c Case) Covers(d rules.Decision) bool {
	known := map[string]bool{}
	for _, r := range c.Decision.Results {
		if r.Status == rules.Hit {
			known[r.RuleNo] = true
		}
	}
	for _, r := range d.Results {
		if r.Status == rules.Hit && !known[r.RuleNo] {
			return false
		}
	}
	return true
}
