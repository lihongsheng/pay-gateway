package consumer

import (
	"context"
	"encoding/json"
	"github.com/lihongsheng/pay-gateway/plugin/payment/bootstrap"
	event2 "github.com/lihongsheng/pay-gateway/plugin/payment/domain/event"
	"github.com/lihongsheng/pay-gateway/plugin/payment/log"
	"go.uber.org/zap"
)

var MchTotalStatistics = new(mchTotalStatistics)

type mchTotalStatistics struct{}

func (p *mchTotalStatistics) GroupName() string {
	return "mchTotalStatistics"
}
func (p *mchTotalStatistics) Message(ctx context.Context, msg string) error {
	ctx, l := log.NewCtx(ctx)
	var eventDetail event2.PaymentOrderStatusEvent
	err := json.Unmarshal([]byte(msg), &eventDetail)
	if err != nil {
		return err
	}
	err = enter.ServiceApiApp.TradeStatisticsService.MchAllOrderStatistics(ctx, &eventDetail, p.GroupName())
	if err != nil {
		l.Error("mchTotalStatistics", zap.Error(err))
	}
	return err
}

func (p *mchTotalStatistics) NotifyClose() {

}
