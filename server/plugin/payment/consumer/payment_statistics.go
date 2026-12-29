package consumer

import (
	"context"
	"encoding/json"
	"github.com/lihongsheng/pay-gateway/plugin/payment/bootstrap"
	event2 "github.com/lihongsheng/pay-gateway/plugin/payment/domain/event"
	"github.com/lihongsheng/pay-gateway/plugin/payment/log"
	"go.uber.org/zap"
)

var TradeStatistics = new(tradeStatistics)

type tradeStatistics struct{}

func (p *tradeStatistics) GroupName() string {
	return groupTradeStatistics
}
func (p *tradeStatistics) Message(ctx context.Context, msg string) error {
	ctx, l := log.NewCtx(ctx)
	var eventDetail event2.PaymentOrderStatusEvent
	err := json.Unmarshal([]byte(msg), &eventDetail)
	if err != nil {
		return err
	}
	// 用消费组名区分交易统计与其他统计任务，同一事件在本组只累计一次。
	err = enter.ServiceApiApp.TradeStatisticsService.HandlePaymentEvent(ctx, &eventDetail, p.GroupName())
	if err != nil {
		l.Error(groupTradeStatistics, zap.Error(err))
	}
	return err
}

func (p *tradeStatistics) NotifyClose() {

}
