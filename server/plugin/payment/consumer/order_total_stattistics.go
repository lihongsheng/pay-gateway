package consumer

import (
	"context"
	"encoding/json"
	event2 "github.com/lihongsheng/pay-gateway/plugin/payment/domain/event"
	"github.com/lihongsheng/pay-gateway/plugin/payment/log"
	"github.com/lihongsheng/pay-gateway/plugin/payment/service/enter"
	"go.uber.org/zap"
)

var OrderTotalStatistics = new(orderTotalStatistics)

type orderTotalStatistics struct{}

func (p *orderTotalStatistics) GroupName() string {
	return "orderTotalStatistics"
}
func (p *orderTotalStatistics) Message(ctx context.Context, msg string) error {
	ctx, l := log.NewCtx(ctx)
	var eventDetail event2.PaymentOrderStatusEvent
	err := json.Unmarshal([]byte(msg), &eventDetail)
	if err != nil {
		return err
	}
	err = enter.ServiceApiApp.TradeStatisticsService.AllOrderStatistics(ctx, &eventDetail, p.GroupName())
	if err != nil {
		l.Error("orderTotalStatistics", zap.Error(err))
	}
	return err
}

func (p *orderTotalStatistics) NotifyClose() {

}
