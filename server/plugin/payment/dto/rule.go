package dto

// RuleConditions 支付侧检查单个账号限额和排除条件的输入。
type RuleConditions struct {
	AccountNO       string   `json:"account_no"`        // 待检查的收单账号编号
	UserLimit       bool     `json:"user_limit"`        // 钱包用户登录是否受限
	MaxLimit        int64    `json:"max_limit"`         // 当日成功支付笔数上限，非正数表示不限
	RequestSuccess  int64    `json:"request_success"`   // 账号当日成功支付笔数
	SuccessAmount   int64    `json:"success_amount"`    // 成功支付金额，单位为分
	MaxAmount       int64    `json:"max_amount"`        // 收款金额上限，单位为分
	FilterAccountNO []string `json:"filter_account_no"` // 本次选路需排除的账号编号列表
	PaymentLimit    bool     `json:"payment_limit"`     // 渠道是否限制该账号收款
}
