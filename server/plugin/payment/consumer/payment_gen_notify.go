package consumer

import (
	"context"
	"encoding/json"
	"github.com/lihongsheng/pay-gateway/plugin/payment/bootstrap"
	event2 "github.com/lihongsheng/pay-gateway/plugin/payment/domain/event"
	"github.com/lihongsheng/pay-gateway/plugin/payment/log"
	"go.uber.org/zap"
)

// PaymentGenNotifyHandler 回调其他系统
var PaymentGenNotifyHandler = new(paymentGenNotify)

type paymentGenNotify struct {
}

func (p *paymentGenNotify) GroupName() string {
	return groupPaymentGenNotify
}
func (p *paymentGenNotify) Message(ctx context.Context, msg string) error {
	ctx, l := log.NewCtx(ctx)
	var eventDetail event2.PaymentOrderStatusEvent
	err := json.Unmarshal([]byte(msg), &eventDetail)
	if err != nil {
		return err
	}
	// 消费支付状态变化，首次成功时建立通知记录，后续重试交给独立的通知消费者。
	err = enter.ServiceApiApp.PaymentService.GenNotifyHandler(ctx, eventDetail)
	if err != nil {
		l.Error(groupPaymentGenNotify, zap.Error(err))
	}
	return err
}

func (p *paymentGenNotify) NotifyClose() {

}
