// Package checkout contains the authenticated order snapshot passed from payment to the hosted checkout.
package checkout

import "github.com/lihongsheng/payment-sdk/enum/payment"

type Amount struct {
	Total    int64  `json:"total"`
	Currency string `json:"currency"`
}
type Summary struct {
	Merchant    string         `json:"merchant"`
	OrderNo     string         `json:"order_no"`
	Subject     string         `json:"subject"`
	Description string         `json:"description"`
	Amount      Amount         `json:"amount"`
	Status      payment.Status `json:"status"`
	ExpiresAt   int64          `json:"expires_at"`
	ServerTime  int64          `json:"server_time"`
	ReturnURL   string         `json:"return_url,omitempty"`
}
type Wallet struct {
	Method payment.Payment
	Score  float64
}

// Scope and scores are for internal use only.
type Snapshot struct {
	Summary
	MerchantNo string   `json:"-"`
	AppNo      string   `json:"-"`
	Wallets    []Wallet `json:"-"`
}
