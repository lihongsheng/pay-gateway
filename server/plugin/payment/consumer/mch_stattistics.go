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
	return groupMchTotalStatistics
}
func (p *mchTotalStatistics) Message(ctx context.Context, msg string) error {
	ctx, l := log.NewCtx(ctx)
	var eventDetail event2.PaymentOrderStatusEvent
	err := json.Unmarshal([]byte(msg), &eventDetail)
	if err != nil {
		return err
	}
	// 按商户维度统计首次订单事件，使用独立消费组与平台总量分别去重。
	err = enter.ServiceApiApp.TradeStatisticsService.MchAllOrderStatistics(ctx, &eventDetail, p.GroupName())
	if err != nil {
		l.Error(groupMchTotalStatistics, zap.Error(err))
	}
	return err
}

func (p *mchTotalStatistics) NotifyClose() {

}
