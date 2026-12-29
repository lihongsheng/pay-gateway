package entity

import (
	"encoding/json"
	"github.com/lihongsheng/pay-gateway/shared/rules"
	"time"
)

// 风控案件的持久化状态，区分规则拒绝和人工驳回。
const (
	CaseStatusPending  = "pending"  // 等待复核
	CaseStatusApproved = "approved" // 人工通过
	CaseStatusRejected = "rejected" // 人工驳回
	CaseStatusDenied   = "denied"   // 规则直接拒绝
)

// Policy 限定商户和应用范围的版本化风控策略。
type Policy struct {
	ID         uint            `json:"id"`                              // 记录主键
	Name       string          `json:"name"`                            // 风控策略名称，最多 120 个字符
	Merchant   string          `json:"merchant"`                        // 策略适用的商户编号
	App        string          `json:"app"`                             // 商户下的应用编号
	Enabled    bool            `json:"enabled"`                         // 策略是否启用
	Version    uint            `json:"version"`                         // 策略版本，保存或切换状态后递增
	Definition json.RawMessage `json:"definition" swaggertype:"object"` // 包含引擎、条件树和处理动作的风控规则 JSON
}

// Case 用于重试比对与人工复核的风控决策记录。
type Case struct {
	PreviousID  uint           `json:"previousId,omitempty"` // 上一条复核记录主键，首次命中时为 0
	ID          uint           `json:"id"`                   // 记录主键
	Merchant    string         `json:"merchant"`             // 原支付单所属商户编号
	App         string         `json:"app"`                  // 商户下的应用编号
	OrderNo     string         `json:"orderNo"`              // 商户订单号，在商户和应用范围内定位订单
	AmountMinor int64          `json:"amountMinor"`          // 订单金额，按币种最小单位计
	Currency    string         `json:"currency"`             // 结算币种代码，如 CNY
	Country     string         `json:"country"`              // 账单国家的两位大写代码，如 CN、US
	Device      string         `json:"device"`               // 发起支付的设备或钱包环境
	Status      string         `json:"status"`               // 处置状态，如 pending、approved、rejected 或 denied
	Reason      string         `json:"reason"`               // 风控动作的命中原因
	Decision    rules.Decision `json:"decision"`             // 规则命中轨迹与最终处置动作的快照
	CreatedAt   time.Time      `json:"createdAt"`            // 记录创建时间
	Reviewer    uint           `json:"reviewer"`             // 人工复核用户主键，尚未复核时为 0
	ReviewedAt  *time.Time     `json:"reviewedAt"`           // 人工复核时间，未复核时为空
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
