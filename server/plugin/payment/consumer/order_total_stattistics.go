package consumer

import (
	"context"
	"encoding/json"
	"github.com/lihongsheng/pay-gateway/plugin/payment/bootstrap"
	event2 "github.com/lihongsheng/pay-gateway/plugin/payment/domain/event"
	"github.com/lihongsheng/pay-gateway/plugin/payment/log"
	"go.uber.org/zap"
)

var OrderTotalStatistics = new(orderTotalStatistics)

type orderTotalStatistics struct{}

func (p *orderTotalStatistics) GroupName() string {
	return groupOrderTotalStatistics
}
func (p *orderTotalStatistics) Message(ctx context.Context, msg string) error {
	ctx, l := log.NewCtx(ctx)
	var eventDetail event2.PaymentOrderStatusEvent
	err := json.Unmarshal([]byte(msg), &eventDetail)
	if err != nil {
		return err
	}
	// 平台总量跨商户汇总，消费组名参与去重，不会占用商户统计的处理记录。
	err = enter.ServiceApiApp.TradeStatisticsService.AllOrderStatistics(ctx, &eventDetail, p.GroupName())
	if err != nil {
		l.Error(groupOrderTotalStatistics, zap.Error(err))
	}
	return err
}

func (p *orderTotalStatistics) NotifyClose() {

}
