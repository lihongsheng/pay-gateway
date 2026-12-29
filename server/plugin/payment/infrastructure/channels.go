package infrastructure

import (
	sdk "github.com/lihongsheng/payment-sdk"
	"github.com/lihongsheng/payment-sdk/config"
	"github.com/lihongsheng/payment-sdk/driver/iface"
	"github.com/lihongsheng/payment-sdk/enum/channel"
)

// Channels 通过同一套 SDK 注册信息提供渠道配置校验、能力查询和实际支付退款客户端。
type Channels struct{}

func (Channels) Payment(id channel.Channel, opts ...config.Option) (iface.Pay, error) {
	return sdk.Payment(id, opts...)
}
func (Channels) Refund(id channel.Channel, opts ...config.Option) (iface.Refund, error) {
	return sdk.Refund(id, opts...)
}
func (Channels) GetPaymentDriver(id channel.Channel) (iface.PaymentDriver, error) {
	return sdk.GetPaymentDriver(id)
}
func (Channels) GetRefundDriver(id channel.Channel) (iface.RefundDriver, error) {
	return sdk.GetRefundDriver(id)
}
func (Channels) ValidateConfig(id channel.Channel, raw string) error {
	return sdk.ValidateConfig(id, raw)
}
func (Channels) ChannelOptions() []*iface.ChannelOption { return sdk.ChannelOptions() }
