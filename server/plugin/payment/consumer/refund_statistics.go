package consumer

import (
	"context"
	"encoding/json"
	event2 "github.com/lihongsheng/pay-gateway/plugin/payment/domain/event"
	"github.com/lihongsheng/pay-gateway/plugin/payment/log"
	"github.com/lihongsheng/pay-gateway/plugin/payment/service/enter"
	"go.uber.org/zap"
)

var RefundStatistics = new(refundStatistics)

type refundStatistics struct{}

func (p *refundStatistics) GroupName() string {
	return "refundStatistics"
}
func (p *refundStatistics) Message(ctx context.Context, msg string) error {
	ctx, l := log.NewCtx(ctx)
	var eventDetail event2.RefundOrderStatusEvent
	err := json.Unmarshal([]byte(msg), &eventDetail)
	if err != nil {
		return err
	}
	err = enter.ServiceApiApp.TradeStatisticsService.HandleRefundEvent(ctx, &eventDetail, p.GroupName())
	if err != nil {
		l.Error("refundStatistics", zap.Error(err))
	}
	return err
}

func (p *refundStatistics) NotifyClose() {

}
