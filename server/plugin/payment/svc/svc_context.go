package svc

import (
	"context"
	"github.com/lihongsheng/pay-gateway/plugin/payment/config"
	"github.com/lihongsheng/pay-gateway/plugin/payment/infrastructure"
	adapter2 "github.com/lihongsheng/pay-gateway/plugin/payment/infrastructure/adapter"
	"github.com/lihongsheng/pay-gateway/plugin/payment/infrastructure/persistence"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"github.com/lihongsheng/pay-gateway/queue"
	"github.com/lihongsheng/pay-gateway/repo/system"
	"github.com/lihongsheng/payment-sdk/enum/channel"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

type ServiceContext struct {
	Unit                repo.UnitOfWork
	Locks               repo.Locker
	Channels            repo.Channels
	Dispatch            repo.Dispatch
	MchRepo             repo.MerchantReader
	AppRepo             repo.ApplicationRepo
	PaymentAccountRepo  repo.PaymentAccountRepo
	PaymentOrderRepo    repo.PaymentOrderRepo
	RefundRepo          repo.RefundRepo
	RouterRepo          repo.RouterRepo
	AggregateAdapter    map[channel.Channel]repo.AggregateUser
	Event               repo.Event
	TradeStatisticsRepo repo.TradeStaticsRepo
	NotifyRepo          repo.NotifyRepo
	EventRecordRepo     repo.EventRecordRepo
	StatisticsRepo      repo.Statistics
	Config              config.Config
}

var ServiceContextApp *ServiceContext

func NewServiceContext(db *gorm.DB, redis *redis.Client, producer queue.Publisher, config config.Config) *ServiceContext {
	ServiceContextApp = &ServiceContext{
		// 定时任务通过此函数发送已提交的订单事件，主题由调用方按支付、退款分别传入。
		Dispatch: func(ctx context.Context, paymentTopic, refundTopic string) error {
			return persistence.Dispatch(ctx, db, producer, paymentTopic, refundTopic)
		},
		Unit: persistence.UnitOfWork{DB: db}, Locks: infrastructure.Locker{Client: redis}, Channels: infrastructure.Channels{},
		Config:              config,
		MchRepo:             system.NewMchRepo(db),
		AppRepo:             persistence.NewApplicationRepo(db, redis),
		PaymentAccountRepo:  persistence.NewPaymentAccountRepo(db, redis),
		PaymentOrderRepo:    persistence.NewPaymentOrderRepo(db, redis),
		RefundRepo:          persistence.NewRefundRepo(db, redis),
		RouterRepo:          persistence.NewRouterRepo(db, redis),
		TradeStatisticsRepo: persistence.NewTradeStaticsRepo(db),
		EventRecordRepo:     persistence.NewEventRecordRepo(db),
		NotifyRepo:          persistence.NewNotifyRepo(db),
		StatisticsRepo:      persistence.NewStatistics(db),
		// 只在这里登记支持钱包授权的渠道。能发起支付的渠道不一定具备网页授权能力。
		AggregateAdapter: map[channel.Channel]repo.AggregateUser{
			channel.Channel_Alipay: adapter2.NewAlipayUser(),
			channel.Channel_Wechat: adapter2.NewWechatUser(redis),
			channel.Channel_Fuiou:  adapter2.NewFuiouUser(),
		},
		Event: infrastructure.NewEvent(producer),
	}
	return ServiceContextApp
}
