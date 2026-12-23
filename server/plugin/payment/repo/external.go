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

type MerchantReader interface {
	GetByMchNo(context.Context, string) (*system.Merchant, error)
	Search(context.Context, admin.MchQueryRequest) ([]*system.Merchant, error)
}
type Channels interface {
	Payment(channel.Channel, ...config.Option) (iface.Pay, error)
	Refund(channel.Channel, ...config.Option) (iface.Refund, error)
	GetPaymentDriver(channel.Channel) (iface.PaymentDriver, error)
	GetRefundDriver(channel.Channel) (iface.RefundDriver, error)
	ValidateConfig(channel.Channel, string) error
	ChannelOptions() []*iface.ChannelOption
}
type Event interface {
	Publish(context.Context, event.Event, string) error
	PublishAfter(context.Context, event.Event, string, time.Duration) error
}
type AggregateUser interface {
	RedirectUrl(ctx context.Context, callbackUrl string, accountDetail *entity.PaymentAccount, paymentMethod payment.Payment) (string, error)
	GetUserOpenID(ctx context.Context, authCode string, accountDetail *entity.PaymentAccount, app *model.Application, paymentMethod payment.Payment) (string, error)
}

// Notify sends one callback and returns the HTTP status. Retry policy belongs to the use case.
type Notify func(context.Context, string, any) (int, error)

type Dispatch func(ctx context.Context, paymentTopic, refundTopic string) error
