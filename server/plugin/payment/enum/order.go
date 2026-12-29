package enum

// 支付单和退款单的状态变更来源。取值写入 status_from，须与历史记录保持一致。
const (
	StatusFromAPI            = "api"            // 通过接口创建支付单或退款单
	StatusFromAPIClose       = "apiClose"       // 接口主动关闭支付单
	StatusFromCallback       = "callback"       // 渠道回调更新对应的支付单或退款单
	StatusFromRefundCallback = "refundCallback" // 退款成功后更新原支付单
	StatusFromConsumerExpire = "consumerExpire" // 消费延迟消息关闭过期订单
	StatusFromCronExpire     = "cronExpire"     // 定时任务补偿关闭过期订单
)

const (
	AggregateCurrency      = "CNY" // 聚合码支付使用人民币
	AppNoPrefix            = "A"   // 应用编号前缀
	PaymentAccountNoPrefix = "P"   // 收单账号编号前缀
)
