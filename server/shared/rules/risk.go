package rules

import (
	"context"
	"time"
)

// 风控决策返回给支付服务的动作。人工复核通过后才能返回 approved。
const (
	RiskActionApproved = "approved" // 放行
	RiskActionReview   = "review"   // 等待人工复核
	RiskActionDeny     = "deny"     // 拒绝支付
)

// RiskRequest is built from the verified application and final order, never from rule input.
type RiskRequest struct {
	Merchant, App, OrderNo string
	AmountMinor            int64
	Country, Device        string
	Currency               string
	At                     time.Time
}
type RiskGate interface {
	Check(context.Context, RiskRequest) (Decision, error)
}
type Application struct {
	Merchant string `json:"merchant"`
	App      string `json:"app"`
	Name     string `json:"name"`
}
type RiskData interface {
	Applications(context.Context) ([]Application, error)
	FailedOrders(context.Context, RiskRequest) (int64, error)
}
