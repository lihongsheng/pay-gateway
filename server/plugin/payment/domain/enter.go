package domain

import (
	"github.com/lihongsheng/pay-gateway/plugin/payment/config"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"github.com/lihongsheng/pay-gateway/shared/rules"
)

type Dependencies struct {
	Risk               rules.RiskGate
	Policy             rules.Router
	PaymentOrderRepo   repo.PaymentOrderRepo
	RefundRepo         repo.RefundRepo
	PaymentAccountRepo repo.PaymentAccountRepo
	RouterRepo         repo.RouterRepo
	Config             config.Config
	Channels           repo.Channels
	Test               bool
}
type ServiceGroup struct {
	PaymentService
	Router
	RefundService
}

// NewServiceGroup 将同一个路由实例交给支付流程和账号查询流程，复用限额与策略判断。
func NewServiceGroup(d Dependencies) *ServiceGroup {
	router := NewRouterService(d.PaymentAccountRepo, d.RouterRepo, d.Channels, d.Policy)
	return &ServiceGroup{PaymentService: NewPaymentService(d, router), RefundService: NewRefundService(d), Router: router}
}
