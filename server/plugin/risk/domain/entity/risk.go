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

func (c Case) SameOrder(q rules.RiskRequest) bool {
	return c.App == q.App && c.Merchant == q.Merchant && c.OrderNo == q.OrderNo && c.AmountMinor == q.AmountMinor && c.Currency == q.Currency && c.Country == q.Country && c.Device == q.Device
}

// Covers reports whether the same rule versions already required review.
// A new hit or a changed policy needs a new review even for the same order.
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
