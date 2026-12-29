package consumer

// 消费支付事件数据，统计路由数据，用于自动切换支付账户。

import (
	"context"
	"encoding/json"
	"github.com/lihongsheng/pay-gateway/plugin/payment/bootstrap"
	event2 "github.com/lihongsheng/pay-gateway/plugin/payment/domain/event"
	"github.com/lihongsheng/pay-gateway/plugin/payment/log"
	"go.uber.org/zap"
)

var RouterStatisticsConsumer = new(routerStatisticsConsumer)

type routerStatisticsConsumer struct{}

func (p *routerStatisticsConsumer) GroupName() string {
	return groupRouterStatistics
}
func (p *routerStatisticsConsumer) Message(ctx context.Context, msg string) error {
	ctx, l := log.NewCtx(ctx)
	var eventDetail event2.PaymentOrderStatusEvent
	err := json.Unmarshal([]byte(msg), &eventDetail)
	if err != nil {
		return err
	}
	// 将渠道请求、成功和受限情况更新到账号日统计，供后续选路时读取。
	err = enter.ServiceApiApp.RouterStatisticsService.HandlePaymentEvent(ctx, &eventDetail)
	if err != nil {
		l.Error("routerStatisticsConsumer", zap.Error(err))
	}
	return err
}

func (p *routerStatisticsConsumer) NotifyClose() {

}
