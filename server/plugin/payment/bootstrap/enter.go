package enter

import (
	"context"

	"github.com/lihongsheng/pay-gateway/config"
	service "github.com/lihongsheng/pay-gateway/plugin/payment/application"
	"github.com/lihongsheng/pay-gateway/plugin/payment/contract"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain"
	"github.com/lihongsheng/pay-gateway/plugin/payment/enum"
	"github.com/lihongsheng/pay-gateway/plugin/payment/infrastructure"
	"github.com/lihongsheng/pay-gateway/plugin/payment/svc"
	"github.com/lihongsheng/pay-gateway/service/system"
)

type ServiceApi struct {
	MchService              system.MchService
	AppService              service.ApplicationService
	PaymentAccount          service.PaymentAccountService
	PaymentService          service.PaymentService
	RefundService           service.RefundService
	Aggregate               service.Aggregate
	TradeOrderService       service.TradeOrderService
	TradeRefundService      service.TradeRefundService
	RouterStatisticsService service.RouterStatisticsService
	TradeStatisticsService  service.TradeStatisticsService
	CheckoutService         service.CheckoutService
}

var ServiceApiApp *ServiceApi

func Init(svc *svc.ServiceContext, domain *domain.ServiceGroup, config config.Config) {
	ServiceApiApp = &ServiceApi{
		MchService:              system.DefaultMch,
		AppService:              service.NewApplicationService(svc.AppRepo, svc.MchRepo),
		PaymentAccount:          service.NewPaymentAccountService(svc.AppRepo, svc.MchRepo, svc.PaymentAccountRepo, svc.Unit, svc.Channels),
		PaymentService:          service.NewPaymentService(infrastructure.Notify, svc.Locks, svc.Channels, svc.PaymentOrderRepo, svc.PaymentAccountRepo, svc.AppRepo, svc.NotifyRepo, svc.Event, domain, svc.Config),
		RefundService:           service.NewRefundService(infrastructure.Notify, svc.Locks, svc.Channels, svc.PaymentOrderRepo, svc.RefundRepo, svc.AppRepo, svc.NotifyRepo, svc.Event, domain, svc.Config),
		Aggregate:               service.NewAggregateService(svc.AppRepo, svc.PaymentOrderRepo, svc.PaymentAccountRepo, svc.AggregateAdapter, svc.Event, domain.PaymentService, domain.Router, config),
		TradeOrderService:       service.NewTradeOrderService(svc.PaymentOrderRepo, svc.MchRepo, svc.AppRepo, svc.PaymentAccountRepo),
		TradeRefundService:      service.NewTradeRefundService(svc.PaymentOrderRepo, svc.RefundRepo, svc.AppRepo, svc.MchRepo, svc.PaymentAccountRepo, domain.RefundService),
		RouterStatisticsService: service.NewRouterStatisticsService(svc.RouterRepo),
		TradeStatisticsService:  service.NewTradeStatisticsService(svc.Unit, svc.MchRepo, svc.AppRepo, svc.PaymentAccountRepo, svc.PaymentOrderRepo, svc.TradeStatisticsRepo, svc.EventRecordRepo, svc.StatisticsRepo),
		CheckoutService:         service.NewCheckoutService(svc.AppRepo, domain.Router, svc.PaymentOrderRepo, svc.AggregateAdapter, domain.PaymentService, svc.Config),
	}
}

// Checkout is bound during InitServices after every plugin has published its contracts.
type Checkout struct {
	service.CheckoutService
	Aggregate service.Aggregate
}

func (c *Checkout) Redirect(ctx context.Context, req *contract.CheckoutRedirect) (string, error) {
	return c.Aggregate.GetRedirectUrl(ctx, req, enum.CashierPayment)
}
