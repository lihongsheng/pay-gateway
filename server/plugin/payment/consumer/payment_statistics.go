package consumer

import (
	"context"
	"encoding/json"
	event2 "github.com/lihongsheng/pay-gateway/plugin/payment/domain/event"
	"github.com/lihongsheng/pay-gateway/plugin/payment/log"
	"github.com/lihongsheng/pay-gateway/plugin/payment/service/enter"
	"go.uber.org/zap"
)

var TradeStatistics = new(tradeStatistics)

type tradeStatistics struct{}

func (p *tradeStatistics) GroupName() string {
	return "tradeStatistics"
}
func (p *tradeStatistics) Message(ctx context.Context, msg string) error {
	ctx, l := log.NewCtx(ctx)
	var eventDetail event2.PaymentOrderStatusEvent
	err := json.Unmarshal([]byte(msg), &eventDetail)
	if err != nil {
		return err
	}
	err = enter.ServiceApiApp.TradeStatisticsService.HandlePaymentEvent(ctx, &eventDetail, p.GroupName())
	if err != nil {
		l.Error("tradeStatistics", zap.Error(err))
	}
	return err
}

func (p *tradeStatistics) NotifyClose() {

}
