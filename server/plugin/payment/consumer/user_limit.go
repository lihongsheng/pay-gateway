package consumer

import (
	"context"
	"encoding/json"
	"github.com/lihongsheng/pay-gateway/plugin/payment/bootstrap"
	event2 "github.com/lihongsheng/pay-gateway/plugin/payment/domain/event"
	"github.com/lihongsheng/pay-gateway/plugin/payment/log"
	"go.uber.org/zap"
)

var UserLimitConsumer = new(userLimitConsumer)

type userLimitConsumer struct{}

func (p *userLimitConsumer) GroupName() string {
	return groupUserLimit
}
func (p *userLimitConsumer) Message(ctx context.Context, msg string) error {
	ctx, l := log.NewCtx(ctx)
	var eventDetail event2.UserLoginLimitEvent
	err := json.Unmarshal([]byte(msg), &eventDetail)
	if err != nil {
		return err
	}
	// 钱包授权受限时更新账号当日限制，后续选路会过滤受限账号。
	err = enter.ServiceApiApp.RouterStatisticsService.HandleUserLimitEvent(ctx, &eventDetail)
	if err != nil {
		l.Error("userLimitConsumer", zap.Error(err))
	}
	return err
}

func (p *userLimitConsumer) NotifyClose() {

}
