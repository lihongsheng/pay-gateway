package application

import (
	"context"

	event2 "github.com/lihongsheng/pay-gateway/plugin/payment/domain/event"
	"github.com/lihongsheng/pay-gateway/plugin/payment/errors"
	"github.com/lihongsheng/pay-gateway/plugin/payment/log"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"go.uber.org/zap"
)

// RouterStatisticsService 按账号维护路由使用的交易和受限指标。
type RouterStatisticsService interface {
	// HandlePaymentEvent 将支付状态变化计入账号当日请求量、成功量和限制状态。
	HandlePaymentEvent(ctx context.Context, event *event2.PaymentOrderStatusEvent) error
	// HandleUserLimitEvent 记录钱包登录限制并刷新应用当日路由统计缓存。
	HandleUserLimitEvent(ctx context.Context, event *event2.UserLoginLimitEvent) error
}

type routerStatisticsService struct {
	routerRepo repo.RouterRepo
}

func NewRouterStatisticsService(routerRepo repo.RouterRepo) RouterStatisticsService {
	return &routerStatisticsService{
		routerRepo: routerRepo,
	}
}

// HandleUserLimitEvent 处理用户登录限制事件
// 微信可能会限制获取用户openid导致支付失败
func (s *routerStatisticsService) HandleUserLimitEvent(ctx context.Context, event *event2.UserLoginLimitEvent) error {
	if !event.UserLimit {
		return nil
	}
	statics := &model.RouterAccountStatistic{
		AppNo:         event.AppNo,
		AccountNo:     event.AccountNo,
		StatisticDate: event.CreateAt,
		UserLimit:     1,
	}
	err := s.routerRepo.Save(ctx, statics)
	// 限制写入后立即刷新当天的路由缓存，刷新失败单独记录，避免重复写入已保存的限制。
	if err == nil {
		cacheErr := s.routerRepo.UpdateCache(ctx, event.AppNo, event.CreateAt)
		if cacheErr != nil {
			log.WithCtx(ctx).Error("更新路由统计缓存失败", zap.Error(cacheErr), zap.String("appNO", event.AppNo), zap.String("date", event.CreateAt.Format("2006-01-02")))
		}
	}
	return err
}

// HandlePaymentEvent 消费支付事件数据，统计路由数据，用于自动切换支付账户。
func (s *routerStatisticsService) HandlePaymentEvent(ctx context.Context, event *event2.PaymentOrderStatusEvent) error {
	if !(event.NewStatus == payment.Status_Pending || event.NewStatus == payment.Status_Success ||
		event.NewStatus == payment.Status_Failed || event.NewStatus == payment.Status_TempFailed) {
		return nil
	}
	statics := s.buildStatistic(event)
	return s.routerRepo.SaveEvent(ctx, statics, event.EventId, event.EventType)
}

func (s *routerStatisticsService) buildStatistic(event *event2.PaymentOrderStatusEvent) *model.RouterAccountStatistic {
	statics := &model.RouterAccountStatistic{
		AppNo:         event.AppNo,
		AccountNo:     event.AccountNo,
		StatisticDate: event.CreateAt,
	}
	switch event.NewStatus {
	case payment.Status_Pending:
		statics.TotalRequests = 1
	case payment.Status_Success:
		statics.SuccessRequests = 1
		statics.SuccessAmount = event.Amount
	case payment.Status_Failed, payment.Status_TempFailed:
		// 进入处理中时已累计请求数。只有未经过这一状态的失败才需要补记一次请求。
		if event.OldStatus != payment.Status_Pending {
			statics.TotalRequests = 1
		}
		statics.FailureRequests = 1
	}
	if event.ErrCode == errors.ErrPaymentLimit {
		statics.PaymentLimit = 1
	}
	return statics
}
