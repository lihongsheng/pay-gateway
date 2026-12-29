package repo

import (
	"context"
	admin "github.com/lihongsheng/pay-gateway/dto/system"
	"github.com/lihongsheng/pay-gateway/model/system"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/event"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/lihongsheng/payment-sdk/config"
	"github.com/lihongsheng/payment-sdk/driver/iface"
	"github.com/lihongsheng/payment-sdk/enum/channel"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"time"
)

// MerchantReader 只读访问系统商户信息。
type MerchantReader interface {
	// GetByMchNo 按商户编号读取商户资料。
	GetByMchNo(context.Context, string) (*system.Merchant, error)
	// Search 按系统商户筛选条件批量读取商户，供交易和报表补齐名称。
	Search(context.Context, admin.MchQueryRequest) ([]*system.Merchant, error)
}

// Channels 封装支付 SDK 的渠道能力和客户端构造。
type Channels interface {
	// Payment 按渠道和账号配置构造支付客户端。
	Payment(channel.Channel, ...config.Option) (iface.Pay, error)
	// Refund 按渠道和账号配置构造退款客户端。
	Refund(channel.Channel, ...config.Option) (iface.Refund, error)
	// GetPaymentDriver 按渠道获取支付驱动，用于查询产品能力及回调应答。
	GetPaymentDriver(channel.Channel) (iface.PaymentDriver, error)
	// GetRefundDriver 按渠道获取退款驱动及其回调应答。
	GetRefundDriver(channel.Channel) (iface.RefundDriver, error)
	// ValidateConfig 按渠道的配置规范校验 JSON，失败时阻止保存。
	ValidateConfig(channel.Channel, string) error
	// ChannelOptions 列出已注册渠道及其配置表单定义。
	ChannelOptions() []*iface.ChannelOption
}

// Event 将领域事件交给消息队列。
type Event interface {
	// Publish 将事件立即发送至指定主题。
	Publish(context.Context, event.Event, string) error
	// PublishAfter 按指定延迟投递事件，延迟为零时立即发送。
	PublishAfter(context.Context, event.Event, string, time.Duration) error
}

// AggregateUser 对接钱包授权和用户身份查询。
type AggregateUser interface {
	// RedirectUrl 使用账号和钱包配置生成携带回跳地址的授权链接。
	RedirectUrl(ctx context.Context, callbackUrl string, accountDetail *entity.PaymentAccount, paymentMethod payment.Payment) (string, error)
	// GetUserOpenID 在指定账号和应用下用授权码换取钱包用户标识。
	GetUserOpenID(ctx context.Context, authCode string, accountDetail *entity.PaymentAccount, app *model.Application, paymentMethod payment.Payment) (string, error)
}

// Notify sends one callback and returns the HTTP status. Retry policy belongs to the use case.
type Notify func(context.Context, string, any) (int, error)

type Dispatch func(ctx context.Context, paymentTopic, refundTopic string) error
