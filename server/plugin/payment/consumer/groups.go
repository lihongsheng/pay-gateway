package consumer

// 消费组名称参与消息订阅和事件去重，调整名称前需核对已有消费记录。
const (
	groupMchTotalStatistics   = "mchTotalStatistics"
	groupOrderTotalStatistics = "orderTotalStatistics"
	groupPaymentCallback      = "paymentCallback"
	groupPaymentGenExpire     = "paymentGenExpire"
	groupPaymentGenNotify     = "paymentGenNotify"
	groupPaymentNotify        = "paymentNotify"
	groupTradeStatistics      = "tradeStatistics"
	groupRefundCallback       = "refundCallback"
	groupRefundNotify         = "refundNotify"
	groupRefundStatistics     = "refundStatistics"
	groupRouterStatistics     = "routerStatistics"
	groupUserLimit            = "userLimit"
)
