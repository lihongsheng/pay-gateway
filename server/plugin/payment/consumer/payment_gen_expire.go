package consumer

import (
	"context"
	"encoding/json"
	"github.com/lihongsheng/pay-gateway/plugin/payment/bootstrap"
	event2 "github.com/lihongsheng/pay-gateway/plugin/payment/domain/event"
	"github.com/lihongsheng/pay-gateway/plugin/payment/log"
	"go.uber.org/zap"
)

var PaymentGenExpire = new(paymentGenExpire)

type paymentGenExpire struct {
}

func (p *paymentGenExpire) GroupName() string {
	return groupPaymentGenExpire
}
func (p *paymentGenExpire) Message(ctx context.Context, msg string) error {
	ctx, l := log.NewCtx(ctx)
	var eventDetail event2.PaymentOrderStatusEvent
	err := json.Unmarshal([]byte(msg), &eventDetail)
	if err != nil {
		return err
	}
	// 状态事件只提供订单线索，由应用层回查订单并决定立即超时还是登记后续检查。
	err = enter.ServiceApiApp.PaymentService.GenPaymentExpireRecord(ctx, eventDetail)
	if err != nil {
		l.Error(groupPaymentGenExpire, zap.Error(err))
	}
	return err
}

func (p *paymentGenExpire) NotifyClose() {

}
