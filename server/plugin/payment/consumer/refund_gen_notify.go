package consumer

import (
	"context"
	"encoding/json"
	"github.com/lihongsheng/pay-gateway/plugin/payment/bootstrap"
	event2 "github.com/lihongsheng/pay-gateway/plugin/payment/domain/event"
	"github.com/lihongsheng/pay-gateway/plugin/payment/log"
	"go.uber.org/zap"
)

// RefundGenNotifyHandler 回调其他系统的处理
var RefundGenNotifyHandler = new(refundGenNotify)

type refundGenNotify struct{}

func (p *refundGenNotify) GroupName() string {
	return groupRefundNotify
}
func (p *refundGenNotify) Message(ctx context.Context, msg string) error {
	ctx, l := log.NewCtx(ctx)
	var eventDetail event2.RefundOrderStatusEvent
	err := json.Unmarshal([]byte(msg), &eventDetail)
	if err != nil {
		return err
	}
	// 按退款成功事件创建首次通知，服务层按退款号判断是否已经生成。
	err = enter.ServiceApiApp.RefundService.GenNotifyHandler(ctx, eventDetail)
	if err != nil {
		l.Error(groupRefundNotify, zap.Error(err))
	}
	return err
}

func (p *refundGenNotify) NotifyClose() {

}
