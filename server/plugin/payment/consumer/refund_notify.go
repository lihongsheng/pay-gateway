package consumer

import (
	"context"
	"encoding/json"
	"github.com/lihongsheng/pay-gateway/plugin/payment/bootstrap"
	event2 "github.com/lihongsheng/pay-gateway/plugin/payment/domain/event"
	"github.com/lihongsheng/pay-gateway/plugin/payment/log"
	"go.uber.org/zap"
)

// RefundNotifyHandler 回调其他系统的处理
var RefundNotifyHandler = new(refundNotify)

type refundNotify struct{}

func (p *refundNotify) GroupName() string {
	return groupRefundNotify
}
func (p *refundNotify) Message(ctx context.Context, msg string) error {
	ctx, l := log.NewCtx(ctx)
	var eventDetail event2.RefundNotifyRetryEvent
	err := json.Unmarshal([]byte(msg), &eventDetail)
	if err != nil {
		return err
	}
	// 重试事件携带原通知编号和轮次，重新读取退款记录后再生成商户通知。
	err = enter.ServiceApiApp.RefundService.NotifyHandler(ctx, eventDetail)
	if err != nil {
		l.Error(groupRefundNotify, zap.Error(err))
	}
	return err
}

func (p *refundNotify) NotifyClose() {

}
