package consumer

import (
	"context"
	"encoding/json"
	"github.com/lihongsheng/pay-gateway/plugin/payment/bootstrap"
	event2 "github.com/lihongsheng/pay-gateway/plugin/payment/domain/event"
	"github.com/lihongsheng/pay-gateway/plugin/payment/log"
	"go.uber.org/zap"
)

// PaymentNotifyHandler 回调其他系统
var PaymentNotifyHandler = new(paymentNotify)

type paymentNotify struct {
}

func (p *paymentNotify) GroupName() string {
	return groupPaymentNotify
}
func (p *paymentNotify) Message(ctx context.Context, msg string) error {
	ctx, l := log.NewCtx(ctx)
	var eventDetail event2.PaymentNotifyRetryEvent
	err := json.Unmarshal([]byte(msg), &eventDetail)
	if err != nil {
		return err
	}
	// 延迟投递和定时补偿共用该入口，服务层先按轮次领取再发送。
	err = enter.ServiceApiApp.PaymentService.NotifyHandler(ctx, eventDetail)
	if err != nil {
		l.Error(groupPaymentNotify, zap.Error(err))
	}
	return err
}

func (p *paymentNotify) NotifyClose() {

}
