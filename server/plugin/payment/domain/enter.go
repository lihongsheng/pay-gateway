package domain

import (
	"github.com/lihongsheng/pay-gateway/plugin/payment/config"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
)

type Dependencies struct {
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

func NewServiceGroup(d Dependencies) *ServiceGroup {
	return &ServiceGroup{PaymentService: NewPaymentService(d), RefundService: NewRefundService(d), Router: NewRouterService(d.PaymentAccountRepo, d.RouterRepo, d.Channels)}
}
