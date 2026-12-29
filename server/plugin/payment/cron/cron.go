package cron

import (
	"context"

	"github.com/lihongsheng/pay-gateway/plugin/payment/svc"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"time"

	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/event"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	"github.com/lihongsheng/pay-gateway/plugin/payment/enum"
	"github.com/lihongsheng/pay-gateway/plugin/payment/log"
	"go.uber.org/zap"
)

type Handler struct {
	svc *svc.ServiceContext
}

func NewJob() *Handler {
	return &Handler{
		svc: svc.ServiceContextApp,
	}
}

// DeleteEventRecord 删除事件处理记录
func (c *Handler) DeleteEventRecord(ctx context.Context) error {
	release, ok, lockErr := c.svc.Locks.Acquire(ctx, "deleteEventRecordJob", 2*time.Minute)
	if lockErr != nil || !ok {
		return lockErr
	}
	defer release()
	err := c.svc.EventRecordRepo.Delete(ctx, time.Now().Add(-time.Hour*24*3))
	if err != nil {
		log.WithCtx(ctx).Error("DeleteEventRecord", zap.Error(err))
		return err
	}
	return nil
}

// DeletePaymentRequestLog 删除支付请求日志
func (c *Handler) DeletePaymentRequestLog(ctx context.Context) error {
	release, ok, lockErr := c.svc.Locks.Acquire(ctx, "deletePaymentLogJob", 2*time.Minute)
	if lockErr != nil || !ok {
		return lockErr
	}
	defer release()
	err := c.svc.PaymentOrderRepo.DeletePaymentRequestLog(ctx, time.Now().Add(-time.Hour*24*7))
	if err != nil {
		log.WithCtx(ctx).Error("DeletePaymentRequestLog", zap.Error(err))
		return err
	}
	return nil
}

// DeleteNotifyRecord 删除通知记录
func (c *Handler) DeleteNotifyRecord(ctx context.Context) error {
	release, ok, lockErr := c.svc.Locks.Acquire(ctx, "deleteNotifyLogJob", 2*time.Minute)
	if lockErr != nil || !ok {
		return lockErr
	}
	defer release()
	err := c.svc.NotifyRepo.Delete(ctx, time.Now().Add(-time.Hour*24))
	if err != nil {
		log.WithCtx(ctx).Error("DeleteNotifyRecord", zap.Error(err))
		return err
	}
	return nil
}

// CronPaymentPushNotifyHandler 支付通知重试
func (c *Handler) CronPaymentPushNotifyHandler(ctx context.Context) error {
	release, ok, lockErr := c.svc.Locks.Acquire(ctx, "CronPaymentPushNotifyHandler", time.Hour)
	if lockErr != nil || !ok {
		return lockErr
	}
	defer release()
	l := log.WithCtx(ctx)
	// 补偿最近一天内到期的支付通知，留出两分钟让正常的延迟消息先处理。
	now := time.Now()
	start := now.Add(-24 * time.Hour)
	end := now.Add(-2 * time.Minute)
	count, err := c.svc.NotifyRepo.CountRetry(ctx, start, end, enum.NotifyType_Payment)
	if err != nil || count == 0 {
		return nil
	}
	var lastId int64
	after := start
	for {
		records, err := c.svc.NotifyRepo.GetRetry(ctx, start, end, after, lastId, 100, enum.NotifyType_Payment)
		if err != nil || len(records) == 0 {
			break
		}
		for _, record := range records {
			err := c.svc.Event.Publish(ctx, &event.PaymentNotifyRetryEvent{
				NotifyID:    record.ID,
				AppNo:       record.AppNo,
				MchNo:       record.MchNo,
				OrderNo:     record.OutNo,
				TradeNo:     record.TradeNo,
				NotifyCount: int(record.NotifyCount),
			}, c.svc.Config.Topic.PaymentNotifyRetry)
			if err != nil {
				l.Error("发送支付回调失败", zap.Error(err), zap.String("order_no", record.OutNo))
			}
		}
		// 同一时刻可能有多条记录，时间和主键一起推进才能从本批末尾准确续扫。
		after = records[len(records)-1].LastNotifyTime
		lastId = records[len(records)-1].ID
		if len(records) < 100 {
			break
		}
	}
	return nil
}

// CronRefundPushNotifyHandler 退款通知重试
func (c *Handler) CronRefundPushNotifyHandler(ctx context.Context) error {
	release, ok, lockErr := c.svc.Locks.Acquire(ctx, "CronRefundPushNotifyHandler", time.Hour)
	if lockErr != nil || !ok {
		return lockErr
	}
	defer release()
	l := log.WithCtx(ctx)
	now := time.Now()
	start := now.Add(-24 * time.Hour)
	end := now.Add(-2 * time.Minute)
	count, err := c.svc.NotifyRepo.CountRetry(ctx, start, end, enum.NotifyType_Refund)
	if err != nil || count == 0 {
		return nil
	}
	var lastId int64
	after := start
	for {
		records, err := c.svc.NotifyRepo.GetRetry(ctx, start, end, after, lastId, 100, enum.NotifyType_Refund)
		if err != nil || len(records) == 0 {
			break
		}
		for _, record := range records {
			// 沿用记录中的重试轮次补发退款事件，由消费者和正常延迟消息竞争同一轮发送权。
			err := c.svc.Event.Publish(ctx, &event.RefundNotifyRetryEvent{
				NotifyID:      record.ID,
				AppNo:         record.AppNo,
				MchNo:         record.MchNo,
				RefundNo:      record.OutNo,
				RefundTradeNo: record.TradeNo,
				NotifyCount:   int(record.NotifyCount),
			}, c.svc.Config.Topic.RefundNotifyRetry)
			if err != nil {
				l.Error("发送退款回调失败", zap.Error(err), zap.String("refund_no", record.OutNo))
			}
		}
		after = records[len(records)-1].LastNotifyTime
		lastId = records[len(records)-1].ID
		if len(records) < 100 {
			break
		}
	}
	return nil
}

// DeleteExpireNotifyRecord 删除过期通知
func (c *Handler) DeleteExpireNotifyRecord(ctx context.Context) error {
	release, ok, lockErr := c.svc.Locks.Acquire(ctx, "DeleteNotifyRecord", time.Hour)
	if lockErr != nil || !ok {
		return lockErr
	}
	defer release()
	err := c.svc.NotifyRepo.Delete(ctx, time.Now().Add(-time.Hour*24))
	if err != nil {
		log.WithCtx(ctx).Error("DeleteExpireNotifyRecord", zap.Error(err))
		return err
	}
	return nil

}

// PaymentExpireRecordJob 处理支付过期订单
func (c *Handler) PaymentExpireRecordJob(ctx context.Context) error {
	release, ok, lockErr := c.svc.Locks.Acquire(ctx, "PaymentExpireRecordJob", time.Hour)
	if lockErr != nil || !ok {
		return lockErr
	}
	defer release()
	l := log.WithCtx(ctx)
	now := time.Now()
	start := now.Add(-time.Hour)
	end := now
	var lastId int64
	after := start
	for {
		records, err := c.svc.PaymentOrderRepo.GetPaymentExpireRecord(ctx, start, end, 100, after, lastId)
		if err != nil || len(records) == 0 {
			break
		}
		var deleteIds []int64
		for _, record := range records {
			payOrder, err := c.svc.PaymentOrderRepo.GetOrderWithCache(ctx, public.QueryPaymentRequest{
				OrderNo: record.OrderNo,
				AppNo:   record.AppNo,
				MchNo:   record.MchNo,
			})
			if err != nil {
				continue
			}
			// 到期记录只是扫描线索，是否超时仍以当前订单为准。未到期或更新失败的记录留待下轮。
			if !payOrder.IsConfirmed() && !payOrder.IsTimeout() {
				continue
			}
			if payOrder.IsTimeout() {
				err := c.svc.PaymentOrderRepo.UpdateStatus(ctx, payOrder, payOrder.Status, map[string]interface{}{
					"status":      payment.Status_TimeOut,
					"status_from": enum.StatusFromCronExpire,
				})
				if err != nil {
					l.Error("更新订单为关闭状态失败", zap.Error(err), zap.String("order_no", record.OrderNo))
					continue
				}
			}
			// 只有已确认或已成功标为超时的订单才清理过期记录。
			deleteIds = append(deleteIds, record.ID)
		}
		if len(deleteIds) > 0 {
			_ = c.svc.PaymentOrderRepo.DeletePaymentExpireRecordByIDs(ctx, deleteIds)
		}
		after = records[len(records)-1].ExpireTime
		lastId = records[len(records)-1].ID
		if len(records) < 100 {
			break
		}
	}
	return nil
}

// DeleteExpireRecord 删除过期支付记录
func (c *Handler) DeleteExpireRecord(ctx context.Context) error {
	release, ok, lockErr := c.svc.Locks.Acquire(ctx, "DeleteExpireRecord", time.Hour)
	if lockErr != nil || !ok {
		return lockErr
	}
	defer release()
	err := c.svc.PaymentOrderRepo.DeletePaymentExpireRecord(ctx, time.Now().Add(-time.Minute*30))
	if err != nil {
		log.WithCtx(ctx).Error("DeleteExpireRecord", zap.Error(err))
		return err
	}
	return nil

}

// DeleteExpireRouterRecord 删除过期路由记录
func (c *Handler) DeleteExpireRouterRecord(ctx context.Context) error {
	release, ok, lockErr := c.svc.Locks.Acquire(ctx, "DeleteExpireRouterRecord", time.Hour)
	if lockErr != nil || !ok {
		return lockErr
	}
	defer release()
	err := c.svc.RouterRepo.DeleteByDate(ctx, time.Now().Add(-time.Hour*24*30))
	if err != nil {
		log.WithCtx(ctx).Error("DeleteExpireRouterRecord", zap.Error(err))
		return err
	}
	return nil
}

func (c *Handler) DispatchOrders(ctx context.Context) error {
	t := c.svc.Config.Topic
	return c.svc.Dispatch(ctx, t.PaymentStatus, t.RefundStatus)
}
