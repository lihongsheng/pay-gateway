package rules

import (
	"context"
	"time"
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
