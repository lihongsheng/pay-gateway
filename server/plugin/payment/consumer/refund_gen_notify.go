package consumer

import (
	"context"
	"encoding/json"
	event2 "github.com/lihongsheng/pay-gateway/plugin/payment/domain/event"
	"github.com/lihongsheng/pay-gateway/plugin/payment/log"
	"github.com/lihongsheng/pay-gateway/plugin/payment/service/enter"
	"go.uber.org/zap"
)

// RefundGenNotifyHandler 回调其他系统的处理
var RefundGenNotifyHandler = new(refundGenNotify)

type refundGenNotify struct{}

func (p *refundGenNotify) GroupName() string {
	return "refundNotify"
}
func (p *refundGenNotify) Message(ctx context.Context, msg string) error {
	ctx, l := log.NewCtx(ctx)
	var eventDetail event2.RefundOrderStatusEvent
	err := json.Unmarshal([]byte(msg), &eventDetail)
	if err != nil {
		return err
	}
	err = enter.ServiceApiApp.RefundService.GenNotifyHandler(ctx, eventDetail)
	if err != nil {
		l.Error("refundNotify", zap.Error(err))
	}
	return err
}

func (p *refundGenNotify) NotifyClose() {

}
