package domain

import (
	"context"
	errors2 "errors"
	"fmt"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"

	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	"github.com/lihongsheng/pay-gateway/plugin/payment/enum"
	"github.com/lihongsheng/pay-gateway/plugin/payment/errors"
	"github.com/lihongsheng/pay-gateway/plugin/payment/log"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/lihongsheng/pay-gateway/plugin/payment/utils"
	"github.com/lihongsheng/payment-sdk/config"
	"github.com/lihongsheng/payment-sdk/config/proxy"
	"github.com/lihongsheng/payment-sdk/driver/dto"
	"github.com/lihongsheng/payment-sdk/driver/iface"
	"github.com/lihongsheng/payment-sdk/enum/channel"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"github.com/lihongsheng/payment-sdk/enum/refund"
	"go.uber.org/zap"
	"net/http"
	"time"
)

// RefundService 控制退款占额、渠道调用和退款状态同步。
type RefundService interface {
	// Refund 按原单锁定可退额度，同一退款号重复请求复用已有记录。
	Refund(ctx context.Context, req *public.RefundRequest, appInfo *model.Application) (*model.RefundOrder, error)
	// Query 查询退款单，仅对已创建或处理中的记录向渠道查单。
	Query(ctx context.Context, req *public.RefundQueryRequest, appInfo *model.Application) (*model.RefundOrder, error)
	// Callback 按退款交易号处理渠道报文，支付回调转入时可复用原支付单和账号。
	Callback(ctx context.Context, req *http.Request, refundTradeNo string, appInfo *model.Application, payOrder *entity.PaymentOrder, account *entity.PaymentAccount) (*dto.CallbackRefundDetail, *model.RefundOrder, error)
}
type refundService struct {
	svc Dependencies
}

func NewRefundService(svc Dependencies) RefundService {
	return &refundService{
		svc: svc,
	}
}
func (s *refundService) Callback(ctx context.Context, req *http.Request, refundTradeNo string, appInfo *model.Application, payOrder *entity.PaymentOrder, account *entity.PaymentAccount) (*dto.CallbackRefundDetail, *model.RefundOrder, error) {
	m, err := s.svc.RefundRepo.GetFromCache(ctx, public.RefundQueryRequest{
		RefundTradeNo: refundTradeNo,
		RefundNo:      "",
		AppNo:         appInfo.AppNo,
		MchNo:         appInfo.MchNo,
	})
	if err != nil {
		if !errors2.Is(err, repo.ErrNotFound) {
			return nil, nil, errors.WrapError(errors.ErrCodeSysError, "系统异常，请稍后再试", err)
		}
		return nil, nil, errors.NewError(errors.ErrPayOrderNotExist, "订单不存在")
	}
	// 独立退款回调需补查原支付单和账号。由支付回调转入时可复用已有上下文。
	if payOrder == nil {
		payOrder, err = s.svc.PaymentOrderRepo.GetOrderWithCache(ctx, public.QueryPaymentRequest{
			OrderNo: m.OrderNo,
			TradeNo: "",
			AppNo:   m.AppNo,
			MchNo:   m.MchNo,
		})
		if err != nil {
			if !errors2.Is(err, repo.ErrNotFound) {
				return nil, nil, errors.WrapError(errors.ErrCodeSysError, "系统异常，请稍后再试", err)
			}
			return nil, nil, errors.NewError(errors.ErrPayOrderNotExist, "订单不存在")
		}
	}
	if account == nil {
		account, err = s.svc.PaymentAccountRepo.GetByAccountNoFormCache(ctx, payOrder.PaymentAccountNo)
		if err != nil {
			return nil, nil, errors.WrapError(errors.ErrCodeSysError, "系统异常，请稍后再试", err)
		}
	}
	payDri, err := s.buildPayDri(payOrder.PaymentMethod, payOrder.PaymentProduct, appInfo, account)
	if err != nil {
		return nil, nil, err
	}
	resp, err := payDri.Callback(ctx, req)
	if err != nil {
		return nil, nil, errors.WrapError(errors.ErrPayChannelNotSupport, "回调处理失败", err)
	}
	l := log.WithCtx(ctx)
	// 诚信付回调必须匹配网关退款号，若同时返回原渠道流水号也要核对。
	if account.Channel == channel.Channel_Chengxinfu.String() && (resp.RefundNo != m.RefundTradeNo || (resp.TradeNo != "" && resp.TradeNo != payOrder.OutMchTradeNo)) {
		return nil, nil, errors.NewError(errors.ErrCodeInvalidParam, "渠道退款单号或原支付流水号不匹配")
	}
	if int64(resp.Status) != m.Status {

		m.Status = int64(refund.Status(resp.Status))
		if resp.TradeRefundNo != "" {
			m.OutMchTradeNo = resp.TradeRefundNo
		}
		// 优先记录渠道给出的成功时间，仅在退款成功且渠道未提供时间时使用本地时间。
		if !resp.SuccessTime.IsZero() {
			m.SuccessTime = resp.SuccessTime
		} else if resp.Status == refund.Status_Success {
			m.SuccessTime = time.Now()
		}
		m.StatusFrom = enum.StatusFromCallback
		if resp.Amount.Total != 0 && resp.Amount.Total != m.RefundAmount {
			return nil, nil, errors.NewError(errors.ErrRefundAmountErr, "退款回调金额不符")
		}
		if err := s.svc.RefundRepo.Save(ctx, m); err != nil {
			return nil, nil, errors.WrapError(errors.ErrCodeSysError, "系统异常，请稍后再试", err)
		}

	}
	// 先保存退款结果，再尝试推进原支付单。后者失败只记日志，不撤销已确认的退款。
	if m.Status == int64(refund.Status_Success) && payOrder.Status == payment.Status_Success {
		updatePaymentErr := s.svc.PaymentOrderRepo.UpdateStatus(ctx, payOrder, payOrder.Status, map[string]interface{}{
			"status":      payment.Status_Refund,
			"status_from": enum.StatusFromRefundCallback,
		})
		if updatePaymentErr != nil {
			l.Error("更新支付订单状态失败", zap.Error(updatePaymentErr))
		}
	}
	return resp, m, nil
}
func (s *refundService) Refund(ctx context.Context, req *public.RefundRequest, appInfo *model.Application) (m *model.RefundOrder, err error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}
	payOrder, err := s.svc.PaymentOrderRepo.GetOrderWithCache(ctx, public.QueryPaymentRequest{
		OrderNo: req.OrderNo,
		TradeNo: "",
		AppNo:   req.AppNo,
		MchNo:   req.MchNo,
	})
	if err != nil {
		if !errors2.Is(err, repo.ErrNotFound) {
			return nil, errors.WrapError(errors.ErrCodeSysError, "系统异常，请稍后再试", err)
		}
		return nil, errors.NewError(errors.ErrPayOrderNotExist, "订单不存在")
	}
	if payOrder.IsPending() {
		return nil, errors.NewError(errors.ErrPayOrderNotPending, "订单未完成支付")
	}
	if req.Amount.Total > payOrder.PaymentAmount {
		return nil, errors.NewError(errors.ErrRefundAmountErr, "退款金额大于支付金额")
	}
	account, err := s.svc.PaymentAccountRepo.GetByAccountNoFormCache(ctx, payOrder.PaymentAccountNo)
	if err != nil {
		return nil, errors.WrapError(errors.ErrCodeSysError, "系统异常，请稍后再试", err)
	}
	if req.Amount.Currency == "" {
		req.Amount.Currency = payOrder.Currency
	}
	m = s.buildRefundModel(req, payOrder)
	// 先按原支付单占用可退额度，避免多笔并发退款各自校验通过后合计超额。
	created, err := s.svc.RefundRepo.Reserve(ctx, m)
	if errors2.Is(err, repo.ErrRefundLimit) {
		return nil, errors.NewError(errors.ErrRefundAmountErr, "退款总金额大于支付金额")
	}
	if err != nil {
		return nil, errors.WrapError(errors.ErrCodeSysError, "退款占额失败", err)
	}
	// 同一退款请求已占额时直接复用原记录，不能再次向渠道发起退款。
	if !created {
		return m, nil
	}
	refundResult, err := s.invokeChannelPayment(ctx, m, payOrder, appInfo, account)
	// 请求失败或缺少响应时无法确认渠道是否受理，保留占额并提示查单。
	if err != nil || refundResult == nil {
		return nil, errors.NewError(errors.ErrRefundPending, "退款结果未确认，请查单")
	}
	m.Status = int64(refundResult.Status)
	m.OutMchTradeNo = refundResult.TradeRefundNo
	c, cancel := context.WithTimeout(context.WithoutCancel(ctx), enum.SaveOrderTimeout)
	defer cancel()
	if err := s.svc.RefundRepo.Save(c, m); err != nil {
		return nil, errors.WrapError(errors.ErrRefundPending, "退款状态已变化，请查单", err)
	}
	return m, nil
}
func (s *refundService) invokeChannelPayment(ctx context.Context, refund *model.RefundOrder, payOrder *entity.PaymentOrder, appInfo *model.Application, account *entity.PaymentAccount) (*dto.RefundDetail, error) {
	payDri, err := s.buildPayDri(payOrder.PaymentMethod, payOrder.PaymentProduct, appInfo, account)
	if err != nil {
		return nil, err
	}
	payReq, err := s.buildChannelPayOrder(refund, payOrder, appInfo, account)
	if err != nil {
		return nil, err
	}
	return payDri.Refund(ctx, payReq)
}
func (s *refundService) buildChannelPayOrder(refund *model.RefundOrder, payOrder *entity.PaymentOrder, appInfo *model.Application, account *entity.PaymentAccount) (*dto.RefundRequest, error) {
	path := fmt.Sprintf(enum.RefundNotify, account.Channel, refund.MchNo, refund.AppNo, refund.RefundTradeNo)
	parse, err := getNotifyUrl(appInfo, s.svc.Config)
	if err != nil {
		return nil, err
	}
	parse = parse.JoinPath(path)
	request := &dto.RefundRequest{
		RefundNo:  refund.RefundTradeNo,
		OrderNo:   payOrder.TradeNo,
		Reason:    refund.Resaon,
		NotifyUrl: "",
		Amount: dto.Amount{
			Total:    refund.RefundAmount,
			Currency: payOrder.Currency,
		},
		Goods: nil,
		OrderAmount: dto.Amount{
			Total:    payOrder.PaymentAmount,
			Currency: payOrder.Currency,
		},
	}
	request.NotifyUrl = parse.String()
	return request, nil
}
func (s *refundService) buildPayDri(paymentMethod payment.Payment, paymentProduct payment.PaymentProduct, appInfo *model.Application, account *entity.PaymentAccount) (iface.Refund, error) {
	opts := []config.Option{
		config.WithPayment(paymentMethod),
		config.WithPaymentProduct(paymentProduct),
		config.WithConfig(account.ChannelConfig),
	}
	if appInfo.ProxyHost != "" && appInfo.ProxyPort > 0 {
		opts = append(opts, config.WithProxy(&proxy.Proxy{
			Host:     appInfo.ProxyHost,
			Port:     int(appInfo.ProxyPort),
			UserName: appInfo.ProxyUser,
			Password: appInfo.ProxyPwd,
		}))
	}
	payDri, err := s.svc.Channels.Refund(channel.Channel(channel.Channel_value[account.Channel]), opts...)
	if err != nil {
		return nil, errors.WrapError(errors.ErrPayChannelNotSupport, fmt.Sprintf("构建[%s]渠道驱动失败:", account.Channel), err)
	}
	return payDri, nil
}
func (s *refundService) buildRefundModel(req *public.RefundRequest, payOrder *entity.PaymentOrder) *model.RefundOrder {
	no, t := utils.GenTradeNo(req.MchNo)
	r := &model.RefundOrder{
		ID:               0,
		PaymentAccountNo: payOrder.PaymentAccountNo,
		AppNo:            req.AppNo,
		MchNo:            req.MchNo,
		Resaon:           req.Reason,
		OrderNo:          payOrder.OrderNo,
		TradeNo:          payOrder.TradeNo,
		RefundTradeNo:    no,
		RefundNo:         req.RefundNo,
		Device:           "",
		RefundAmount:     req.Amount.Total,
		PaymentAmount:    payOrder.PaymentAmount,
		Currency:         req.Amount.Currency,
		Status:           int64(refund.Status_Created),
		StatusFrom:       enum.StatusFromAPI,
		NotifyURL:        req.NotifyUrl,
		NotifyStatus:     0,
		OutMchTradeNo:    "",
		ExtParam:         req.PassBackParams,
		CreatedAt:        utils.GetGenIDTimestamp(t),
		RefundFrom:       int64(req.RefundFrom),
	}
	return r
}
func (s *refundService) Query(ctx context.Context, req *public.RefundQueryRequest, appInfo *model.Application) (*model.RefundOrder, error) {
	m, err := s.svc.RefundRepo.GetFromCache(ctx, public.RefundQueryRequest{
		RefundTradeNo: req.RefundTradeNo,
		RefundNo:      req.RefundNo,
		AppNo:         appInfo.AppNo,
		MchNo:         appInfo.MchNo,
	})
	if err != nil {
		if !errors2.Is(err, repo.ErrNotFound) {
			return nil, errors.WrapError(errors.ErrCodeSysError, "系统异常，请稍后再试", err)
		}
		return nil, errors.NewError(errors.ErrPayOrderNotExist, "订单不存在")
	}
	// 只向渠道查询已创建或处理中的退款，其余状态直接返回本地记录。
	if !(m.Status == int64(refund.Status_Created) || m.Status == int64(refund.Status_Pending)) {
		return m, nil
	}
	payOrder, err := s.svc.PaymentOrderRepo.GetOrderWithCache(ctx, public.QueryPaymentRequest{
		OrderNo: m.OrderNo,
		TradeNo: m.TradeNo,
		AppNo:   m.AppNo,
		MchNo:   m.MchNo,
	})
	if err != nil {
		if !errors2.Is(err, repo.ErrNotFound) {
			return nil, errors.WrapError(errors.ErrCodeSysError, "系统异常，请稍后再试", err)
		}
		return nil, errors.NewError(errors.ErrPayOrderNotExist, "订单不存在")
	}
	account, err := s.svc.PaymentAccountRepo.GetByAccountNoFormCache(ctx, payOrder.PaymentAccountNo)
	if err != nil {
		return nil, errors.WrapError(errors.ErrCodeSysError, "系统异常，请稍后再试", err)
	}
	payDri, err := s.buildPayDri(payOrder.PaymentMethod, payOrder.PaymentProduct, appInfo, account)
	if err != nil {
		return nil, err
	}
	resp, err := payDri.Query(ctx, dto.RefundQuery{
		RefundNo: m.RefundTradeNo,
		OrderNo:  m.TradeNo,
		TradeNo:  m.OutMchTradeNo,
	})
	if err != nil {
		return nil, errors.WrapError(errors.ErrCodeSysError, "查询失败，请稍后再试", err)
	}
	if int64(resp.Status) != int64(m.Status) {

		m.Status = int64(resp.Status)
		m.OutMchTradeNo = resp.TradeRefundNo
		err := s.svc.RefundRepo.Save(ctx, m)
		if err != nil {
			return nil, errors.WrapError(errors.ErrCodeSysError, "更新订单状态失败", err)
		}

	}
	return m, nil
}
func (s *refundService) getRefundLockKey(orderNo, appNo string) string {
	return fmt.Sprintf(enum.CacheLockRefund, orderNo, appNo)
}
