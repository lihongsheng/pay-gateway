package application

import (
	"context"
	errors2 "errors"
	"fmt"
	"github.com/lihongsheng/pay-gateway/plugin/payment/config"

	"net/http"
	"time"

	"github.com/lihongsheng/pay-gateway/plugin/payment/domain"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/event"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	enum2 "github.com/lihongsheng/pay-gateway/plugin/payment/enum"
	"github.com/lihongsheng/pay-gateway/plugin/payment/errors"

	"github.com/lihongsheng/pay-gateway/plugin/payment/log"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/lihongsheng/pay-gateway/plugin/payment/utils"

	channel2 "github.com/lihongsheng/payment-sdk/enum/channel"
	refund2 "github.com/lihongsheng/payment-sdk/enum/refund"
	"go.uber.org/zap"
)

// RefundService 编排退款、查单和异步通知。
type RefundService interface {
	// Refund 校验应用归属并申请退款，返回商户退款号对应的处理结果。
	Refund(ctx context.Context, req *public.RefundRequest) (*public.RefundResponse, error)
	// Query 按退款标识查询，必要时向渠道确认最新状态。
	Query(ctx context.Context, req *public.RefundQueryRequest) (*public.RefundResponse, error)
	// Callback 按网关退款交易号处理原始渠道回调，返回渠道应答正文。
	Callback(ctx context.Context, req *http.Request, appNo string, refundTradeNo string) (string, error)
	// PublishCallback 按渠道决定同步处理、异步投递或提示通过查单确认。
	PublishCallback(ctx context.Context, req *http.Request, channel string, mchNo string, appNo string, refundTradeNo string) (response string, err error)
	// GenNotifyHandler 退款成功后按退款号去重并首次通知商户。
	GenNotifyHandler(ctx context.Context, req event.RefundOrderStatusEvent) error
	// NotifyHandler 按退款号和重试轮次领取任务并重新通知商户。
	NotifyHandler(ctx context.Context, req event.RefundNotifyRetryEvent) error
}

type refundService struct {
	sendCallback     repo.Notify
	locks            repo.Locker
	channels         repo.Channels
	paymentOrderRepo repo.PaymentOrderRepo
	refundRepo       repo.RefundRepo
	appRepo          repo.ApplicationRepo
	notifyRepo       repo.NotifyRepo
	event            repo.Event
	domain           *domain.ServiceGroup

	config config.Config
}

func NewRefundService(notify repo.Notify, locks repo.Locker, channels repo.Channels,
	paymentOrderRepo repo.PaymentOrderRepo,
	refundRepo repo.RefundRepo,
	appRepo repo.ApplicationRepo,
	notifyRepo repo.NotifyRepo,
	event repo.Event,
	domain *domain.ServiceGroup,

	config config.Config,
) RefundService {
	return &refundService{sendCallback: notify, locks: locks, channels: channels,
		paymentOrderRepo: paymentOrderRepo,
		refundRepo:       refundRepo,
		appRepo:          appRepo,
		notifyRepo:       notifyRepo,
		event:            event,
		domain:           domain,

		config: config,
	}
}

func (s *refundService) NotifyHandler(ctx context.Context, req event.RefundNotifyRetryEvent) error {
	l := log.WithCtx(ctx)
	// 按退款号和轮次领取通知，同一支付单下的多笔退款分别重试。
	claimed, err := s.notifyRepo.Claim(ctx, req.NotifyID, enum2.NotifyType_Refund, req.NotifyCount, req.MchNo, req.AppNo, req.RefundNo)
	if err != nil || !claimed {
		return err
	}
	refund, err := s.refundRepo.GetFromCache(ctx, public.RefundQueryRequest{
		RefundNo: req.RefundNo,
		AppNo:    req.AppNo,
		MchNo:    req.MchNo,
	})
	if err != nil {
		return err
	}

	return s.notify(ctx, l, refund, req.NotifyCount, req.NotifyID)
}

func (s *refundService) GenNotifyHandler(ctx context.Context, req event.RefundOrderStatusEvent) error {
	if !(req.NewStatus == refund2.Status_Success) {
		return nil
	}
	key := fmt.Sprintf("notify:Refund:%s:%s:%s", req.MchNo, req.AppNo, req.RefundNo)
	release, lock, err := s.locks.Acquire(ctx, key, time.Minute)
	if err != nil {
		return err
	}
	if !lock {
		return errors.NewError(errors.ErrPayPending, "通知处理中")
	}
	defer release()
	l := log.WithCtx(ctx)
	refund, err := s.refundRepo.GetFromCache(ctx, public.RefundQueryRequest{
		RefundNo: req.RefundNo,
		AppNo:    req.AppNo,
		MchNo:    req.MchNo,
	})
	if err != nil {
		return err
	}
	if refund.NotifyURL == "" {
		l.Warn("回调地址不存在", zap.Any("req", req))
		return nil
	}
	notify, err := s.notifyRepo.Get(ctx, req.MchNo, req.AppNo, enum2.NotifyType_Refund, req.RefundNo)
	if err != nil && !errors2.Is(err, repo.ErrNotFound) {
		return err
	}
	// 已有记录的发送进度由重试流程负责，重复成功事件不再触发首次通知。
	if notify != nil {
		return nil
	}
	notify = s.buildNotifyRecord(req, refund)
	err = s.notifyRepo.Save(ctx, notify)
	if err != nil {
		return err
	}

	return s.notify(ctx, l, refund, 1, notify.ID)
}

func (s *refundService) notify(ctx context.Context, l *zap.Logger, refund *model.RefundOrder, notifyCount int, notifyId int64) error {
	statusCode, err := s.sendCallback(ctx, refund.NotifyURL, s.buildSuccessNotifyRequest(refund))
	if err != nil {
		l.Error("退款回调处理失败", zap.Error(err), zap.String("refundTradeNo", refund.RefundTradeNo), zap.String("app_no", refund.AppNo), zap.String("mch_no", refund.MchNo))
	}
	// 商户未返回 HTTP 200 时先持久化重试时间，再发布延迟事件。耗尽次数只标记通知失败。
	if err != nil || statusCode != http.StatusOK {
		if notifyCount < enum2.NotifyRetryMax {
			next := notifyCount + 1
			delay := time.Duration(next) * enum2.NotifyRetryStep
			if err := s.notifyRepo.Retry(ctx, notifyId, time.Now().Add(delay).Truncate(time.Second)); err != nil {
				return err
			}
			return s.event.PublishAfter(ctx, &event.RefundNotifyRetryEvent{
				Base:     event.Base{EventId: fmt.Sprintf("notify:%d:%d", notifyId, next)},
				NotifyID: notifyId, NotifyCount: next, MchNo: refund.MchNo, AppNo: refund.AppNo, RefundNo: refund.RefundNo, RefundTradeNo: refund.RefundTradeNo,
			}, s.config.Topic.RefundNotifyRetry, delay)
		} else {
			err = s.notifyRepo.UpdateStatus(ctx, notifyId, enum2.NotifyStatus_Fail, "已达最大重试次数")
			_ = s.refundRepo.ConfirmNotifyStatus(ctx, refund.MchNo, refund.AppNo, refund.ID, enum2.NotifyStatus_Fail)
		}
	}
	if err == nil && statusCode == http.StatusOK {
		err = s.notifyRepo.UpdateStatus(ctx, notifyId, enum2.NotifyStatus_Success, fmt.Sprintf("httpStatus:%d", http.StatusOK))
		_ = s.refundRepo.ConfirmNotifyStatus(ctx, refund.MchNo, refund.AppNo, refund.ID, enum2.NotifyStatus_Success)
	}
	return err
}

func (s *refundService) buildSuccessNotifyRequest(refundOrder *model.RefundOrder) *public.NotifyRefundRequest {
	return &public.NotifyRefundRequest{
		AppNo:         refundOrder.AppNo,
		MchNo:         refundOrder.MchNo,
		OrderNo:       refundOrder.OrderNo,
		RefundNo:      refundOrder.RefundNo,
		RefundTradeNo: refundOrder.RefundTradeNo,
		OutTradeNo:    refundOrder.OutMchTradeNo,
		Status:        refund2.Status_Success,
	}
}

func (s *refundService) buildNotifyRecord(req event.RefundOrderStatusEvent, refund *model.RefundOrder) *model.NotifyRecord {
	t := time.Now()
	return &model.NotifyRecord{
		NotifyType:     int64(enum2.NotifyType_Refund),
		AppNo:          req.AppNo,
		MchNo:          req.MchNo,
		Resaon:         "",
		OutNo:          req.RefundNo,
		TradeNo:        req.RefundTradeNo,
		NotifyURL:      refund.NotifyURL,
		ResResult:      "",
		NotifyCount:    1,
		NotifyStatus:   int64(enum2.NotifyStatus_Init),
		LastNotifyTime: t.Add(time.Minute),
		CreatedAt:      t,
		UpdatedAt:      t,
	}
}

func (s *refundService) PublishCallback(ctx context.Context, req *http.Request, channel string, mchNo string, appNo string, refundTradeNo string) (response string, err error) {
	l := log.WithCtx(ctx)
	// 诚信付同步处理退款回调，中信通过查单确认，其余渠道走异步消费。
	if channel == channel2.Channel_Chengxinfu.String() {
		return s.Callback(ctx, req, appNo, refundTradeNo)
	}
	if channel == channel2.Channel_Citic.String() {
		return "", errors.NewError(errors.ErrPayChannelNotSupport, "中信退款结果请通过查询确认")
	}
	eventInfo := event.NewRefundCallbackEvent(req, mchNo, appNo, channel, refundTradeNo)
	payDri, err := s.channels.GetRefundDriver(channel2.Channel(channel2.Channel_value[channel]))
	if err != nil {
		return "", err
	}
	err = s.event.Publish(ctx, eventInfo, s.config.Topic.RefundCallback)
	if err != nil {
		l.Error("支付回调处理失败", zap.Error(err), zap.String("refundTradeNo", refundTradeNo), zap.String("app_no", appNo), zap.String("mch_no", mchNo))
		return "", err
	}
	return payDri.CallbackResponse(), nil
}

func (s *refundService) Callback(ctx context.Context, req *http.Request, appNo string, refundTradeNo string) (string, error) {
	l := log.WithCtx(ctx)
	appInfo, err := s.appRepo.GetByAppNoFormCache(ctx, appNo)
	if err != nil {
		l.Error("应用不存在", zap.Error(err), zap.Any("app_no", appNo))
		return "", errors.WrapError(errors.ErrAppNotExist, "应用不存在", err)
	}
	body, _ := utils.GetRequestBody(req)
	l.Info("退款回调处理开始", zap.String("refundTradeNo", refundTradeNo), zap.String("body", string(body)), zap.String("mch_no", appInfo.MchNo))
	refundDetail, _, err := s.domain.RefundService.Callback(ctx, req, refundTradeNo, appInfo, nil, nil)
	if err != nil {
		l.Error("Callback", zap.Error(err), zap.Any("req", req))
		return "", err
	}
	return refundDetail.Response, nil
}

func (s *refundService) Query(ctx context.Context, req *public.RefundQueryRequest) (*public.RefundResponse, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}
	l := log.WithCtx(ctx)
	appInfo, err := getAppInfoFromCtx(ctx, req.AppNo, s.appRepo)
	if err != nil {
		l.Error("应用不存在", zap.Error(err), zap.Any("req", req))
		return nil, errors.WrapError(errors.ErrAppNotExist, "应用不存在", err)
	}
	req.MchNo = appInfo.MchNo
	refundDetail, err := s.domain.RefundService.Query(ctx, req, appInfo)
	if err != nil {
		l.Error("Refund", zap.Error(err), zap.Any("req", req))
		return nil, err
	}
	return buildRefundResponse(refundDetail), nil
}

func (s *refundService) Refund(ctx context.Context, req *public.RefundRequest) (*public.RefundResponse, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}
	l := log.WithCtx(ctx)
	appInfo, err := getAppInfoFromCtx(ctx, req.AppNo, s.appRepo)
	if err != nil {
		l.Error("应用不存在", zap.Error(err), zap.Any("req", req))
		return nil, errors.WrapError(errors.ErrAppNotExist, "应用不存在", err)
	}
	req.MchNo = appInfo.MchNo
	refundDetail, err := s.domain.RefundService.Refund(ctx, req, appInfo)
	if err != nil {
		l.Error("Refund", zap.Error(err), zap.Any("req", req))
		return nil, err
	}
	return buildRefundResponse(refundDetail), nil
}

func buildRefundResponse(refundDetail *model.RefundOrder) *public.RefundResponse {
	r := &public.RefundResponse{
		OrderNo:  refundDetail.OrderNo,
		RefundNo: refundDetail.RefundNo,
		Amount: public.Amount{
			Total:    refundDetail.RefundAmount,
			Currency: refundDetail.Currency,
		},
		Status:           refund2.Status(refundDetail.Status),
		RefundTradeNo:    refundDetail.RefundTradeNo,
		RefundOutTradeNo: refundDetail.OutMchTradeNo,
		OrderAmount: public.Amount{
			Total: refundDetail.PaymentAmount,
		},
		PassBackParams: refundDetail.ExtParam,
	}
	return r
}
