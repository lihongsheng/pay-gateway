package application

import (
	"context"
	errors2 "errors"
	"fmt"
	"github.com/lihongsheng/pay-gateway/plugin/payment/config"
	"net/http"
	"time"

	"github.com/lihongsheng/pay-gateway/plugin/payment/contextkey"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/event"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	enum2 "github.com/lihongsheng/pay-gateway/plugin/payment/enum"
	"github.com/lihongsheng/pay-gateway/plugin/payment/errors"

	"github.com/lihongsheng/pay-gateway/plugin/payment/log"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"

	"github.com/lihongsheng/payment-sdk/enum"
	channel2 "github.com/lihongsheng/payment-sdk/enum/channel"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"go.uber.org/zap"
)

// CallbackReply 封装支付回调处理后返回给渠道的响应。
type CallbackReply struct {
	Body    string      // 按渠道协议返回的原始应答正文
	Headers http.Header // 渠道要求的应答头，可能包含签名信息
}

// PaymentService 支付服务
type PaymentService interface {
	// Payment 校验应用与订单后发起支付，请求缺少追踪号时使用 requestID。
	Payment(ctx context.Context, req *public.PaymentOrder, requestID string) (*public.PaymentOrderResponse, error)
	// Query 查询支付状态并转换为商户可见的订单详情。
	Query(ctx context.Context, req *public.QueryPaymentRequest) (*public.PaymentOrderDetail, error)
	// Close 按应用和订单标识请求关闭未确认的支付单。
	Close(ctx context.Context, req *public.QueryPaymentRequest) error
	// Callback 解析原始渠道请求并更新订单，返回应答头和正文，isTest 标识测试回调。
	Callback(ctx context.Context, req *http.Request, appNo string, orderNo string, isTest bool) (response CallbackReply, err error)
	// PublishCallback 按渠道决定同步处理或发布回调事件，失败时不返回成功应答。
	PublishCallback(ctx context.Context, req *http.Request, channel string, mchNo string, appNo string, orderNo string, isTest bool) (response CallbackReply, err error)
	// GenNotifyHandler 支付成功后按订单去重，创建通知记录并首次通知商户。
	GenNotifyHandler(ctx context.Context, req event.PaymentOrderStatusEvent) error
	// NotifyHandler 领取指定轮次的支付通知，失败时按重试策略安排下一次发送。
	NotifyHandler(ctx context.Context, req event.PaymentNotifyRetryEvent) error
	// GenPaymentExpireRecord 按最新订单状态处理超时或登记到期检查任务。
	GenPaymentExpireRecord(ctx context.Context, req event.PaymentOrderStatusEvent) error
}

type paymentService struct {
	sendCallback       repo.Notify
	locks              repo.Locker
	channels           repo.Channels
	paymentOrderRepo   repo.PaymentOrderRepo
	paymentAccountRepo repo.PaymentAccountRepo
	appRepo            repo.ApplicationRepo
	notifyRepo         repo.NotifyRepo
	event              repo.Event
	domain             *domain.ServiceGroup
	config             config.Config
}

func NewPaymentService(notify repo.Notify, locks repo.Locker, channels repo.Channels,
	paymentOrderRepo repo.PaymentOrderRepo,
	paymentAccountRepo repo.PaymentAccountRepo,
	appRepo repo.ApplicationRepo,
	notifyRepo repo.NotifyRepo,
	event repo.Event,
	domain *domain.ServiceGroup,
	config config.Config,
) PaymentService {
	return &paymentService{sendCallback: notify, locks: locks, channels: channels,
		paymentOrderRepo:   paymentOrderRepo,
		paymentAccountRepo: paymentAccountRepo,
		appRepo:            appRepo,
		notifyRepo:         notifyRepo,
		event:              event,
		domain:             domain,
		config:             config,
	}
}

func (s *paymentService) GenPaymentExpireRecord(ctx context.Context, req event.PaymentOrderStatusEvent) error {
	if !(req.NewStatus == payment.Status_Pending || req.NewStatus == payment.Status_TempFailed) {
		return nil
	}
	l := log.WithCtx(ctx)
	payOrder, err := s.paymentOrderRepo.GetOrderWithCache(ctx, public.QueryPaymentRequest{
		OrderNo: req.OrderNo,
		TradeNo: "",
		AppNo:   req.AppNo,
		MchNo:   req.MchNo,
	})
	if err != nil {
		return err
	}
	// 事件可能延迟到达。已超时则直接尝试更新，否则写入过期记录供定时任务扫描。
	if payOrder.IsTimeout() {
		err := s.paymentOrderRepo.UpdateStatus(ctx, payOrder, payOrder.Status, map[string]interface{}{
			"status":      payment.Status_TimeOut,
			"status_from": enum2.StatusFromConsumerExpire,
		})
		if err != nil {
			l.Error("更新订单状态失败", zap.Error(err), zap.String("order_no", req.OrderNo))
		}
		return err
	}
	te := time.Unix(payOrder.TimeExpire, 0)
	err = s.paymentOrderRepo.SavePaymentExpireRecord(ctx, &model.PaymentExpireRecord{
		AppNo:      payOrder.AppNo,
		MchNo:      payOrder.MchNo,
		OrderNo:    payOrder.OrderNo,
		TradeNo:    payOrder.TradeNo,
		ExpireTime: te,
	})
	if err != nil {
		l.Error("保存订单过期记录失败", zap.Error(err), zap.String("order_no", req.OrderNo))
	}

	return nil
}

func (s *paymentService) NotifyHandler(ctx context.Context, req event.PaymentNotifyRetryEvent) error {
	l := log.WithCtx(ctx)
	// 以通知编号、订单归属和重试轮次领取任务，旧消息或重复投递未领取成功时直接结束。
	claimed, err := s.notifyRepo.Claim(ctx, req.NotifyID, enum2.NotifyType_Payment, req.NotifyCount, req.MchNo, req.AppNo, req.OrderNo)
	if err != nil || !claimed {
		return err
	}
	payOrder, err := s.paymentOrderRepo.GetOrderWithCache(ctx, public.QueryPaymentRequest{
		OrderNo: req.OrderNo,
		TradeNo: "",
		AppNo:   req.AppNo,
		MchNo:   req.MchNo,
	})
	if err != nil {
		return err
	}

	return s.notify(ctx, l, payOrder, req.NotifyCount, req.NotifyID)
}

// GenNotifyHandler 回调其他系统
func (s *paymentService) GenNotifyHandler(ctx context.Context, req event.PaymentOrderStatusEvent) error {
	if !(req.NewStatus == payment.Status_Success) {
		return nil
	}
	key := fmt.Sprintf("notify:Payment:%s:%s:%s", req.MchNo, req.AppNo, req.OrderNo)
	release, lock, err := s.locks.Acquire(ctx, key, time.Minute)
	if err != nil {
		return err
	}
	if !lock {
		return errors.NewError(errors.ErrPayPending, "通知处理中")
	}
	defer release()
	l := log.WithCtx(ctx)
	payOrder, err := s.paymentOrderRepo.GetOrderWithCache(ctx, public.QueryPaymentRequest{
		OrderNo: req.OrderNo,
		TradeNo: "",
		AppNo:   req.AppNo,
		MchNo:   req.MchNo,
	})
	if err != nil {
		return err
	}
	if payOrder.NotifyURL == "" {
		l.Warn("回调地址不存在", zap.String("order_no", req.OrderNo))
		return nil
	}
	// 在锁内检查已有记录，重复的支付成功事件不能重新启动首轮通知。
	notify, err := s.notifyRepo.Get(ctx, req.MchNo, req.AppNo, enum2.NotifyType_Payment, req.OrderNo)
	if err != nil && !errors2.Is(err, repo.ErrNotFound) {
		return err
	}
	if notify != nil {
		return nil
	}
	notify = s.buildNotifyRecord(req, payOrder)
	err = s.notifyRepo.Save(ctx, notify)
	if err != nil {
		return err
	}

	return s.notify(ctx, l, payOrder, 1, notify.ID)
}

func (s *paymentService) notify(ctx context.Context, l *zap.Logger, payOrder *entity.PaymentOrder, notifyCount int, notifyId int64) error {
	statusCode, err := s.sendCallback(ctx, payOrder.NotifyURL, s.buildSuccessNotifyRequest(payOrder))
	if err != nil {
		l.Error("支付回调处理失败", zap.Error(err), zap.String("OrderNo", payOrder.OrderNo), zap.String("app_no", payOrder.AppNo), zap.String("mch_no", payOrder.MchNo))
	}

	// 仅 HTTP 200 视为商户确认。失败时先写下次执行时间，再按轮次递增延迟投递。
	if err != nil || statusCode != http.StatusOK {
		if notifyCount < enum2.NotifyRetryMax {
			next := notifyCount + 1
			delay := time.Duration(next) * enum2.NotifyRetryStep
			if err := s.notifyRepo.Retry(ctx, notifyId, time.Now().Add(delay).Truncate(time.Second)); err != nil {
				return err
			}
			return s.event.PublishAfter(ctx, &event.PaymentNotifyRetryEvent{
				Base:     event.Base{EventId: fmt.Sprintf("notify:%d:%d", notifyId, next)},
				NotifyID: notifyId, NotifyCount: next, MchNo: payOrder.MchNo, AppNo: payOrder.AppNo, OrderNo: payOrder.OrderNo, TradeNo: payOrder.TradeNo,
			}, s.config.Topic.PaymentNotifyRetry, delay)
		} else {
			err = s.notifyRepo.UpdateStatus(ctx, notifyId, enum2.NotifyStatus_Fail, "已达最大重试次数")
			_ = s.paymentOrderRepo.ConfirmNotifyStatus(ctx, payOrder.MchNo, payOrder.AppNo, payOrder.ID, enum2.NotifyStatus_Fail)
		}
	}
	if err == nil && statusCode == http.StatusOK {
		err = s.notifyRepo.UpdateStatus(ctx, notifyId, enum2.NotifyStatus_Success, fmt.Sprintf("httpStatus:%d", http.StatusOK))
		_ = s.paymentOrderRepo.ConfirmNotifyStatus(ctx, payOrder.MchNo, payOrder.AppNo, payOrder.ID, enum2.NotifyStatus_Success)
	}
	return err
}

func (s *paymentService) buildSuccessNotifyRequest(payOrder *entity.PaymentOrder) *public.NotifyPaymentRequest {
	return &public.NotifyPaymentRequest{
		AppNo:      payOrder.AppNo,
		MchNo:      payOrder.MchNo,
		OrderNo:    payOrder.OrderNo,
		TradeNo:    payOrder.TradeNo,
		OutTradeNo: payOrder.OutMchTradeNo,
		Status:     payment.Status_Success,
	}
}

func (s *paymentService) buildNotifyRecord(req event.PaymentOrderStatusEvent, payOrder *entity.PaymentOrder) *model.NotifyRecord {
	t := time.Now()
	return &model.NotifyRecord{
		NotifyType:     int64(enum2.NotifyType_Payment),
		AppNo:          req.AppNo,
		MchNo:          req.MchNo,
		Resaon:         "",
		OutNo:          req.OrderNo,
		TradeNo:        req.TradeNo,
		NotifyURL:      payOrder.NotifyURL,
		ResResult:      "",
		NotifyCount:    1,
		NotifyStatus:   int64(enum2.NotifyStatus_Init),
		LastNotifyTime: t.Add(time.Minute),
		CreatedAt:      t,
		UpdatedAt:      t,
	}
}

func (s *paymentService) PublishCallback(ctx context.Context, req *http.Request, channel string, mchNo string, appNo string, orderNo string, isTest bool) (response CallbackReply, err error) {
	l := log.WithCtx(ctx)
	// 中信需在验签、核对订单和落库之后返回动态签名头与加密报文。
	if channel == channel2.Channel_Citic.String() || channel == channel2.Channel_Chengxinfu.String() {
		return s.Callback(ctx, req, appNo, orderNo, isTest)
	}
	// 异步渠道先保存请求快照并发布事件，发布成功后才向渠道返回约定应答。
	eventInfo := event.NewPaymentCallbackEvent(req, mchNo, appNo, channel, orderNo, isTest)
	payDri, err := s.channels.GetPaymentDriver(channel2.Channel(channel2.Channel_value[channel]))
	if err != nil {
		return CallbackReply{}, err
	}
	err = s.event.Publish(ctx, eventInfo, s.config.Topic.PaymentCallback)
	if err != nil {
		l.Error("支付回调处理失败", zap.Error(err), zap.String("trade_no", orderNo), zap.String("app_no", appNo), zap.String("mch_no", mchNo))
		return CallbackReply{}, err
	}
	return CallbackReply{Body: payDri.CallbackResponse()}, nil
}

func (s *paymentService) Callback(ctx context.Context, req *http.Request, appNo string, orderNo string, isTest bool) (response CallbackReply, err error) {
	l := log.WithCtx(ctx)
	appInfo, err := s.appRepo.GetByAppNoFormCache(ctx, appNo)
	if err != nil {
		return CallbackReply{}, errors.WrapError(errors.ErrAppNotExist, "应用不存在", err)
	}
	detail, payOrder, account, err := s.domain.PaymentService.Callback(ctx, req, appInfo, orderNo)
	if err != nil {
		l.Error("回调处理失败", zap.Error(err), zap.String("orderNo", orderNo), zap.String("app_no", appNo), zap.String("mch_no", appInfo.MchNo))
		return CallbackReply{}, err
	}
	l.Info("回调处理成功", zap.String("orderNo", orderNo))
	if isTest && detail != nil && detail.Status == payment.Status_Success {
		// 测试环境回调处理
		gErr := s.paymentAccountRepo.SetPayValidateSuccess(ctx, account.AccountNo)
		if gErr != nil {
			l.Error("回调处理失败PaymentAccountRepo", zap.Error(err), zap.String("orderNo", orderNo), zap.String("app_no", appNo), zap.String("mch_no", appInfo.MchNo))
		}
	}
	response = CallbackReply{Body: detail.Response, Headers: detail.ResponseHeaders}
	// 支付和退款共用回调地址时，按渠道解析出的事件类型分派给退款服务。
	if detail.EventAction == enum.Event_REFUND && detail.EventRefund != nil {
		_, _, err := s.domain.RefundService.Callback(ctx, req, detail.EventRefund.RefundNo, appInfo, payOrder, account)
		if err != nil {
			l.Error("回调处理失败", zap.Error(err), zap.String("orderNo", orderNo), zap.String("app_no", appNo), zap.String("mch_no", appInfo.MchNo))
			return CallbackReply{}, err
		}
	}
	return response, nil
}

func (s *paymentService) Close(ctx context.Context, req *public.QueryPaymentRequest) error {
	if err := req.Validate(); err != nil {
		return err
	}
	l := log.WithCtx(ctx)
	appInfo, err := getAppInfoFromCtx(ctx, req.AppNo, s.appRepo)
	if err != nil {
		return err
	}
	req.MchNo = appInfo.MchNo
	err = s.domain.PaymentService.Close(ctx, *req, appInfo)
	if err != nil {
		l.Error("Close", zap.Error(err), zap.Any("req", req))
		return err
	}
	return nil
}

func (s *paymentService) Query(ctx context.Context, req *public.QueryPaymentRequest) (*public.PaymentOrderDetail, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}
	l := log.WithCtx(ctx)
	appInfo, err := getAppInfoFromCtx(ctx, req.AppNo, s.appRepo)
	if err != nil {
		return nil, err
	}
	req.MchNo = appInfo.MchNo
	order, err := s.domain.PaymentService.Query(ctx, req, appInfo)
	if err != nil {
		l.Error("Query", zap.Error(err), zap.Any("req", req))
		return nil, err
	}
	return buildPaymentOrderDetail(order), nil
}

func buildPaymentOrderDetail(req *entity.PaymentOrder) *public.PaymentOrderDetail {
	r := &public.PaymentOrderDetail{
		Order: public.Order{
			OrderNo: req.OrderNo,
			Amount: public.Amount{
				Total:    req.PaymentAmount,
				Currency: req.Currency,
			},
			Goods:    make([]public.Goods, 0, len(req.PaymentOrderProducts)),
			Subject:  req.OrderSubject,
			Desc:     req.OrderDesc,
			CreateAt: time.Unix(req.OrderCreate, 0),
		},
		RedirectUrl:    req.RedirectURL,
		NotifyUrl:      req.NotifyURL,
		PassBackParams: req.ExtParam,
		Status:         req.Status,
		TradeNo:        req.TradeNo,
		OutTradeNo:     req.OutMchTradeNo,
		Create:         req.CreatedAt,
	}
	for _, product := range req.PaymentOrderProducts {
		r.Order.Goods = append(r.Order.Goods, public.Goods{
			Name:     product.ProductName,
			Sku:      product.Sku,
			Price:    product.Price,
			Quantity: int(product.Quantity),
			Desc:     product.ProductDesc,
		})
	}
	return r
}

func (s *paymentService) Payment(ctx context.Context, req *public.PaymentOrder, requestID string) (*public.PaymentOrderResponse, error) {
	l := log.WithCtx(ctx)
	if err := req.Validate(); err != nil {
		return nil, err
	}
	appInfo, err := getAppInfoFromCtx(ctx, req.AppNo, s.appRepo)
	if err != nil {
		return nil, errors.WrapError(errors.ErrAppNotExist, "应用不存在", err)
	}
	req.MchNo = appInfo.MchNo
	if req.RequestID == "" {
		req.RequestID = requestID
	}
	if req.AccountNo == "" && appInfo.MultiChannel == enum2.MultiChannel_Enable {
		return nil, errors.NewError(errors.ErrPayChannelNotSupport, "多渠道模式下请指定支付渠道")
	}
	payOrder, err := preparePaymentOrder(ctx, s.paymentOrderRepo, req)
	if err != nil {
		return nil, err
	}
	result, _, err := s.domain.PaymentService.Payment(ctx, payOrder, req, appInfo, func(account *entity.PaymentAccount) (string, error) {
		return getSelfCallbackUrl(appInfo, account, req.Order.OrderNo, enum2.PaymentNotify, s.config)
	})
	if err != nil {
		l.Error("Payment", zap.Error(err), zap.String("order_no", req.Order.OrderNo))
		return nil, err
	}
	return result, nil
}

// getAppInfoFromCtx 优先复用验签时加载的应用，未注入时才按应用编号查询。
func getAppInfoFromCtx(ctx context.Context, appNo string, appRepo repo.ApplicationRepo) (*model.Application, error) {
	appInfo := contextkey.GetAppInfo(ctx)
	// 已验签的应用必须与业务请求一致，不能改用请求里的其他应用编号重新查询。
	if appInfo != nil {
		if appNo != appInfo.AppNo {
			return nil, errors.NewError(errors.ErrAppNotExist, "应用不存在")
		}
		return appInfo, nil
	}
	return appRepo.GetByAppNoFormCache(ctx, appNo)
}
