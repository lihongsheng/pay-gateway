package domain

import (
	"context"
	errors2 "errors"
	"fmt"
	config3 "github.com/lihongsheng/pay-gateway/plugin/payment/config"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	"github.com/lihongsheng/pay-gateway/plugin/payment/enum"
	"github.com/lihongsheng/pay-gateway/plugin/payment/errors"
	"github.com/lihongsheng/pay-gateway/plugin/payment/log"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/lihongsheng/pay-gateway/shared/rules"
	config2 "github.com/lihongsheng/payment-sdk/config"
	"github.com/lihongsheng/payment-sdk/config/proxy"
	"github.com/lihongsheng/payment-sdk/driver/dto"
	"github.com/lihongsheng/payment-sdk/driver/iface"
	"github.com/lihongsheng/payment-sdk/enum/channel"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	errors3 "github.com/lihongsheng/payment-sdk/errors"
	"go.uber.org/zap"
	"net/http"
	"net/url"
	"time"
)

// PaymentService 处理支付幂等、风控、占单和渠道结果。
type PaymentService interface {
	// Payment 传入已有收银台订单或 nil，选路后通过 callback 取得通知地址，占单成功才调用渠道。
	Payment(ctx context.Context, payOrder *entity.PaymentOrder, req *public.PaymentOrder, appInfo *model.Application, callback func(*entity.PaymentAccount) (string, error)) (*public.PaymentOrderResponse, *entity.PaymentOrder, error)
	// Query 读取本地订单，仍在处理时通过原收单账号向渠道查单。
	Query(ctx context.Context, req *public.QueryPaymentRequest, appInfo *model.Application) (*entity.PaymentOrder, error)
	// Close 按原支付账号关单，渠道不支持时允许仅在本地关闭。
	Close(ctx context.Context, req public.QueryPaymentRequest, appInfo *model.Application) error
	// Callback 依据原账号解析回调并校验订单，返回渠道详情、支付订单及账号。
	Callback(ctx context.Context, req *http.Request, appInfo *model.Application, orderNO string) (detail *dto.CallbackPayDetail, payOrder *entity.PaymentOrder, account *entity.PaymentAccount, err error)
}
type paymentService struct {
	svc    Dependencies
	router Router
}

func NewPaymentService(d Dependencies, router Router) PaymentService {
	return &paymentService{svc: d, router: router}
}
func (s *paymentService) Callback(ctx context.Context, req *http.Request, appInfo *model.Application, orderNO string) (detail *dto.CallbackPayDetail, payOrder *entity.PaymentOrder, account *entity.PaymentAccount, err error) {
	payOrder, err = s.svc.PaymentOrderRepo.GetOrderWithCache(ctx, public.QueryPaymentRequest{
		OrderNo: orderNO,
		TradeNo: "",
		AppNo:   appInfo.AppNo,
		MchNo:   appInfo.MchNo,
	})
	if err != nil {
		return nil, nil, nil, errors.WrapCode(errors.ErrPayOrderNotExist, err)
	}
	// 按原订单绑定的账号解析回调，不能用当前路由重新选择验签配置。
	account, err = s.svc.PaymentAccountRepo.GetByAccountNoFormCache(ctx, payOrder.PaymentAccountNo)
	if err != nil {
		return nil, nil, nil, errors.WrapCode(errors.ErrPayChannelNotSupport, err)
	}
	payDri, err := s.buildPayDri(payOrder.PaymentMethod, payOrder.PaymentProduct, appInfo, account)
	if err != nil {
		return nil, nil, nil, err
	}
	detail, err = payDri.Callback(ctx, req)
	if err != nil {
		return nil, nil, nil, errors.WrapError(errors.ErrPayChannelNotSupport, "回调处理失败", err)
	}
	// 中信和诚信付回传的订单号对应网关交易号，支付成功时还需核对金额和币种。
	if account.Channel == channel.Channel_Citic.String() || account.Channel == channel.Channel_Chengxinfu.String() {
		if detail.OrderNo != payOrder.TradeNo || (detail.Status == payment.Status_Success && (detail.PayAmount.Total != payOrder.PaymentAmount || detail.PayAmount.Currency != payOrder.Currency)) {
			return nil, nil, nil, errors.NewError(errors.ErrPayAmountErr, "渠道回调订单号、金额或币种不匹配")
		}
	}
	// 只推进仍在处理中的订单，重复回调到达后不再改写终态和渠道流水号。
	if payOrder.IsPending() {
		updates := make(map[string]interface{})
		updates["out_mch_trade_no"] = detail.TradeNo
		updates["status"] = detail.Status
		updates["status_from"] = "callback"
		err = s.svc.PaymentOrderRepo.UpdateStatus(ctx, payOrder, payOrder.Status, updates)
		if err != nil {
			return nil, nil, nil, errors.WrapError(errors.ErrCodeSysError, "更新订单状态失败", err)
		}
		payOrder.SetStatus(detail.Status)
		payOrder.OutMchTradeNo = detail.TradeNo

	}
	return detail, payOrder, account, nil
}
func (s *paymentService) Close(ctx context.Context, req public.QueryPaymentRequest, appInfo *model.Application) error {
	payOrder, err := s.svc.PaymentOrderRepo.GetOrderWithCache(ctx, req)
	if err != nil {
		if !errors2.Is(err, repo.ErrNotFound) {
			return errors.WrapError(errors.ErrCodeSysError, "系统异常，请稍后再试", err)
		}
		return errors.NewError(errors.ErrPayOrderNotExist, "订单不存在")
	}
	if !payOrder.IsPending() {
		return errors.NewError(errors.ErrPayOrderNotPending, "支付中订单才可关闭")
	}
	account, err := s.svc.PaymentAccountRepo.GetByAccountNoFormCache(ctx, payOrder.PaymentAccountNo)
	if err != nil {
		return errors.WrapError(errors.ErrPayChannelNotSupport, "获取支付账户失败", err)
	}
	payDri, err := s.buildPayDri(payOrder.PaymentMethod, payOrder.PaymentProduct, appInfo, account)
	if err != nil {
		return errors.WrapCode(errors.ErrPayChannelNotSupport, err)
	}
	err = payDri.Close(ctx, dto.CloseQuery{
		OrderNo: payOrder.TradeNo,
		TradeNo: "",
	})
	if err != nil {
		// 渠道明确不支持关单时允许本地关闭，其他错误需保留原状态。
		if !errors3.IsNoSupport(err) {
			return errors.WrapError(errors.ErrPayChannelNotSupport, "关闭订单失败", err)
		}
	}
	err = s.svc.PaymentOrderRepo.UpdateStatus(ctx, payOrder, payOrder.Status, map[string]interface{}{
		"status":      payment.Status_Close,
		"status_from": "apiClose",
	})
	if err != nil {
		zap.L().Error("更新订单为关闭状态失败",
			zap.String("tradeNo", payOrder.TradeNo),
			zap.String("mchNo", payOrder.MchNo),
			zap.Error(err))
	}
	return err
}
func (s *paymentService) Query(ctx context.Context, req *public.QueryPaymentRequest, appInfo *model.Application) (*entity.PaymentOrder, error) {
	payOrder, err := s.svc.PaymentOrderRepo.GetOrderWithCache(ctx, *req)
	if err != nil {
		return nil, errors.WrapCode(errors.ErrPayOrderNotExist, err)
	}
	// 只有尚在处理的交易才向渠道查单，避免查询结果覆盖已确认的状态。
	if !payOrder.IsPending() {
		return payOrder, nil
	}
	account, err := s.svc.PaymentAccountRepo.GetByAccountNoFormCache(ctx, payOrder.PaymentAccountNo)
	if err != nil {
		return nil, errors.WrapError(errors.ErrPayChannelNotSupport, "获取支付账户失败", err)
	}
	payDri, err := s.buildPayDri(payOrder.PaymentMethod, payOrder.PaymentProduct, appInfo, account)
	if err != nil {
		return nil, errors.WrapCode(errors.ErrPayChannelNotSupport, err)
	}
	resp, err := payDri.Query(ctx, dto.Query{
		OrderNo: payOrder.TradeNo,
		TradeNo: "",
	})
	if err != nil {
		return nil, errors.WrapCode(errors.ErrPayChannelNotSupport, err)
	}
	updates := make(map[string]interface{})
	if resp.Status != payOrder.Status {
		updates["status"] = resp.Status
	}
	oldStatus := payOrder.Status
	payOrder.SetStatus(resp.Status)
	// 查单只补齐缺失的渠道流水号，保留首次记录的对账依据。
	if payOrder.OutMchTradeNo == "" && resp.TradeNo != "" {
		payOrder.OutMchTradeNo = resp.TradeNo
		updates["out_mch_trade_no"] = payOrder.OutMchTradeNo
	}
	if len(updates) > 0 {
		l := log.WithCtx(ctx)
		err := s.svc.PaymentOrderRepo.UpdateStatus(ctx, payOrder, oldStatus, updates)
		if err != nil {
			l.Error("更新支付订单失败", zap.Error(err), zap.Any("updates", updates), zap.String("RefundTradeNo", payOrder.TradeNo), zap.String("mchNo", payOrder.MchNo))
			return nil, err
		}
	}
	return payOrder, nil
}
func (s *paymentService) Payment(ctx context.Context, payOrder *entity.PaymentOrder, req *public.PaymentOrder, appInfo *model.Application, callback func(*entity.PaymentAccount) (string, error)) (*public.PaymentOrderResponse, *entity.PaymentOrder, error) {
	var err error
	if req.AppNo != appInfo.AppNo || req.MchNo != appInfo.MchNo {
		return nil, nil, errors.NewError(errors.ErrCodeInvalidParam, "商户与应用不匹配")
	}
	if payOrder == nil {
		// 直连支付没有传入收银台订单，先按商户、应用和商户订单号查找历史请求。
		payOrder, err = s.svc.PaymentOrderRepo.GetOrderWithCache(ctx, public.QueryPaymentRequest{
			OrderNo: req.Order.OrderNo,
			TradeNo: "",
			AppNo:   req.AppNo,
			MchNo:   req.MchNo,
		})
		if err != nil && !errors2.Is(err, repo.ErrNotFound) {
			return nil, nil, errors.WrapError(errors.ErrCodeSysError, "系统异常扫后再试", err)
		}
	}
	var m *entity.PaymentOrder
	// 重试必须指向同一笔交易，先核对归属、金额和账单国家，再判断是否允许重新支付。
	if payOrder != nil {
		if payOrder.PaymentAmount != req.Order.Amount.Total || payOrder.Currency != req.Order.Amount.Currency || payOrder.OrderNo != req.Order.OrderNo || payOrder.AppNo != req.AppNo || payOrder.MchNo != req.MchNo {
			return nil, nil, errors.NewError(errors.ErrPayAmountErr, "订单归属、金额或币种不匹配")
		}
		if payOrder.Country != req.Order.Country {
			return nil, nil, errors.NewError(errors.ErrCodeInvalidParam, "账单国家与原订单不一致")
		}
		if !payOrder.IsRetry() || payOrder.IsTimeout() {
			return existingPayment(payOrder), payOrder, nil
		}
	}
	// 只有确实需要发起渠道请求的订单才进入风控，并且必须在选账号和占单前通过。
	if err := s.checkRisk(ctx, req); err != nil {
		return nil, nil, err
	}
	account, err := s.router.Select(ctx, appInfo, public.QueryCheckoutPaymentMethod{Country: req.Order.Country, Device: req.Device(), PaymentMethod: req.PaymentMethod, PaymentProduct: req.PaymentProduct}, RouteOptions{Pinned: req.AccountNo, Amount: &req.Order.Amount})
	if err != nil {
		return nil, nil, err
	}
	selfCallback, err := callback(account)
	if err != nil {
		return nil, nil, err
	}
	if payOrder != nil {
		m = payOrder
		m.PaymentProduct = req.PaymentProduct
		m.PaymentMethod = req.PaymentMethod
		m.PaymentAccountNo = account.AccountNo
		m.UserOpenid = req.Payer.OpenID
		m.Device = string(req.Device())
	} else {
		m = buildModel(req, appInfo, account)
	}
	tradeNo := m.TradeNo
	if err := m.Validate(); err != nil {
		return nil, nil, err
	}
	l := log.WithCtx(ctx)
	// 先在数据库占单，再调用渠道。并发请求未抢到时只读回匹配的订单，避免重复扣款。
	if err := s.svc.PaymentOrderRepo.Reserve(ctx, m); err != nil {
		if !errors2.Is(err, repo.ErrOrderChanged) {
			return nil, nil, errors.WrapError(errors.ErrCodeSysError, "支付占单失败", err)
		}
		existing, lookupErr := s.svc.PaymentOrderRepo.GetModel(ctx, public.QueryPaymentRequest{MchNo: m.MchNo, AppNo: m.AppNo, OrderNo: m.OrderNo}, nil)
		if lookupErr == nil && existing.PaymentAmount == m.PaymentAmount && existing.Currency == m.Currency {
			return &public.PaymentOrderResponse{OrderNo: existing.OrderNo, TradeNo: existing.TradeNo, Status: payment.Status(existing.Status), Amount: public.Amount{Total: existing.PaymentAmount, Currency: existing.Currency}}, nil, nil
		}
		return nil, nil, errors.WrapError(errors.ErrCodeSysError, "支付占单失败", err)
	}
	payRes, err := s.invokeChannelPayment(ctx, req, appInfo, account, tradeNo, selfCallback)
	l.Info("支付结果", zap.Any("payRes", payRes), zap.Any("err", err))
	if err == nil && payRes == nil {
		err = fmt.Errorf("empty channel response")
	}
	if err != nil {
		// 只有渠道明确限付才允许重试。超时或空响应无法证明扣款失败，需保留处理中状态并查单。
		if !errors3.IsPaymentLimited(err) {
			return nil, m, errors.WrapError(errors.ErrPayPending, "支付结果未确认，请查单", err)
		}
		m.ThirdMsg = err.Error()
		m.Retry++
		if m.Retry <= enum.MaxRetryPaymentLimit {
			m.SetErrStatus(payment.Status_TempFailed, errors.ErrPaymentLimit)
		} else {
			m.SetErrStatus(payment.Status_Failed, errors.ErrPayFail)
		}
	} else {
		m.SetStatus(payRes.Status)
		if payRes.TradeNo != "" {
			m.OutMchTradeNo = payRes.TradeNo
		}
	}
	// 渠道已受理时客户端可能已断开，给落库单独的超时时间，同时用原状态防止覆盖先到的回调。
	c, cancel := context.WithTimeout(context.WithoutCancel(ctx), enum.SaveOrderTimeout)
	defer cancel()
	if m.Status != payment.Status_Pending || m.OutMchTradeNo != "" {
		if saveErr := s.svc.PaymentOrderRepo.UpdateStatus(c, m, payment.Status_Pending, map[string]interface{}{"status": m.Status, "retry": m.Retry, "third_msg": m.ThirdMsg, "third_code": m.ThirdCode, "out_mch_trade_no": m.OutMchTradeNo}); saveErr != nil {
			return nil, m, errors.WrapError(errors.ErrPayPending, "支付状态已变化，请查单", saveErr)
		}
	}
	if err != nil {
		if m.Retry > enum.MaxRetryPaymentLimit {
			return nil, m, errors.WrapError(errors.ErrPayFail, "支付失败", err)
		}
		return nil, m, errors.WrapError(errors.ErrRetryFail, "支付失败，正在重试", err)
	}
	return &public.PaymentOrderResponse{
		OrderNo:    m.OrderNo,
		TradeNo:    m.TradeNo,
		OutTradeNo: payRes.TradeNo,
		Amount: public.Amount{
			Total:    m.PaymentAmount,
			Currency: req.Order.Amount.Currency,
		},
		Status:      m.Status,
		Action:      &payRes.Action,
		RedirectURL: m.RedirectURL,
	}, m, nil
}
func (s *paymentService) invokeChannelPayment(ctx context.Context, req *public.PaymentOrder, appInfo *model.Application, account *entity.PaymentAccount, tradeNo string, selfCallback string) (*dto.PayResponse, error) {
	// 仅在测试环境用指定账号模拟渠道限付，验证支付重试流程。
	if s.svc.Test && account.AccountNo == "P6b5e44d8e7c00" {
		return nil, errors3.ErrorPaymentLimited("此商家的收款功能已被限制")
	}
	payDri, err := s.buildPayDri(req.PaymentMethod, req.PaymentProduct, appInfo, account)
	if err != nil {
		return nil, err
	}
	payReq := buildChannelPayOrder(req, tradeNo, selfCallback)
	log.WithCtx(ctx).Info("支付请求", zap.Any("payReq", payReq))
	return payDri.Pay(ctx, payReq)
}
func (s *paymentService) buildPayDri(paymentMethod payment.Payment, paymentProduct payment.PaymentProduct, appInfo *model.Application, account *entity.PaymentAccount) (iface.Pay, error) {
	opts := []config2.Option{
		config2.WithPayment(paymentMethod),
		config2.WithPaymentProduct(paymentProduct),
		config2.WithConfig(account.ChannelConfig),
	}
	if appInfo.ProxyHost != "" && appInfo.ProxyPort > 0 {
		opts = append(opts, config2.WithProxy(&proxy.Proxy{
			Host:     appInfo.ProxyHost,
			Port:     int(appInfo.ProxyPort),
			UserName: appInfo.ProxyUser,
			Password: appInfo.ProxyPwd,
		}))
	}
	payDri, err := s.svc.Channels.Payment(channel.Channel(channel.Channel_value[account.Channel]), opts...)
	if err != nil {
		return nil, errors.WrapError(errors.ErrPayChannelNotSupport, fmt.Sprintf("构建[%s]渠道驱动失败:", account.Channel), err)
	}
	return payDri, nil
}
func buildModel(req *public.PaymentOrder, appInfo *model.Application, account *entity.PaymentAccount) *entity.PaymentOrder {
	result := &entity.PaymentOrder{
		PaymentAccountNo:     account.AccountNo,
		AppNo:                req.AppNo,
		MchNo:                req.MchNo,
		OrderSubject:         req.Order.Subject,
		PaymentMethod:        req.PaymentMethod,
		PaymentProduct:       req.PaymentProduct,
		OrderNo:              req.Order.OrderNo,
		OutMchTradeNo:        "",
		Device:               string(req.Device()),
		Country:              req.Order.Country,
		System:               "",
		OrderAmount:          req.Order.Amount.Total,
		PaymentAmount:        req.Order.Amount.Total,
		UserPaymentAmount:    0,
		Currency:             req.Order.Amount.Currency,
		Status:               payment.Status_Created,
		StatusFrom:           "api",
		TimeExpire:           req.TimeExpire,
		OrderCreate:          req.Order.CreateAt.Unix(),
		ExtParam:             req.PassBackParams,
		RedirectURL:          req.RedirectUrl,
		NotifyURL:            req.NotifyUrl,
		OrderDesc:            req.Order.Desc,
		ThirdCode:            "",
		ThirdMsg:             "",
		CreatedAt:            time.Now(),
		PaymentOrderProducts: make([]entity.Product, 0, len(req.Order.Goods)),
		UserOpenid:           req.Payer.OpenID,
		Retry:                enum.MaxRetryPaymentDefault,
	}
	if result.TimeExpire == 0 {
		result.TimeExpire = time.Now().Add(enum.DefaultExpireTime).Unix()
	}
	result.SetTradeNo()
	if len(req.Order.Goods) > 0 {
		for _, item := range req.Order.Goods {
			result.PaymentOrderProducts = append(result.PaymentOrderProducts, entity.Product{
				TradeNo:     result.TradeNo,
				ProductName: item.Name,
				AppNo:       req.AppNo,
				MchNo:       req.MchNo,
				Quantity:    int64(item.Quantity),
				Price:       int64(item.Price),
				Sku:         item.Sku,
				ProductDesc: item.Desc,
				URL:         "",
				OrderNo:     req.Order.OrderNo,
			})
		}
	}
	return result
}

// buildChannelPayOrder 将网关交易号和回调地址交给渠道，商户通知地址留给网关异步使用。
func buildChannelPayOrder(req *public.PaymentOrder, tradeNo string, selfCallback string) *dto.PayOrder {
	request := &dto.PayOrder{
		Order: dto.Order{
			OrderNo: tradeNo,
			Amount: dto.Amount{
				Total:    req.Order.Amount.Total,
				Currency: req.Order.Amount.Currency,
			},
			PayAmount: dto.Amount{
				Total:    req.Order.Amount.Total,
				Currency: req.Order.Amount.Currency,
			},
			Goods:    make([]dto.Goods, 0, len(req.Order.Goods)),
			Subject:  req.Order.Subject,
			Desc:     req.Order.Desc,
			CreateAt: req.Order.CreateAt,
		},
		Payer: dto.Payer{
			OpenID:  req.Payer.OpenID,
			UnionID: req.Payer.UnionID,
			AppID:   req.Payer.AppID,
		},
		RedirectUrl:    req.RedirectUrl,
		TimeExpire:     req.TimeExpire,
		NotifyUrl:      selfCallback,
		PassBackParams: req.PassBackParams,
		SettleInfo:     nil,
		SceneInfo:      nil,
		RiskFund:       nil,
		AlipayExtra:    nil,
	}
	if req.Order.Goods != nil {
		for _, v := range req.Order.Goods {
			request.Order.Goods = append(request.Order.Goods, dto.Goods{
				Name:     v.Name,
				Sku:      v.Sku,
				Price:    v.Price,
				Quantity: v.Quantity,
				Desc:     v.Desc,
			})
		}
	}
	if req.SceneInfo != nil {
		request.SceneInfo = &dto.SceneInfo{
			ClientIp: req.SceneInfo.ClientIp,
			DeviceID: req.SceneInfo.DeviceID,
			Device:   req.SceneInfo.Device,
			System:   req.SceneInfo.System,
		}
		if req.SceneInfo.ApplicationInfo != nil {
			request.SceneInfo.ApplicationInfo = dto.ApplicationInfo{
				AppName:    req.SceneInfo.ApplicationInfo.AppName,
				Url:        req.SceneInfo.ApplicationInfo.Url,
				AppPackage: req.SceneInfo.ApplicationInfo.AppPackage,
			}
		}
	}
	return request
}
func (s *paymentService) getPaymentLockKey(orderNo, appNo string) string {
	return fmt.Sprintf(enum.CacheLockPayment, orderNo, appNo)
}
func getNotifyUrl(appInfo *model.Application, cfg config3.Config) (*url.URL, error) {
	var parse *url.URL
	var err error
	if appInfo.IsCustomerDomain == 1 && appInfo.CustomerDomain != "" {
		parse, err = url.Parse(appInfo.CustomerDomain)
		if err != nil {
			return nil, errors.WrapError(errors.ErrCodeInvalidParam, "构建支付回调地址失败", err)
		}
		parse = parse.JoinPath(cfg.ProxyNotifyPrefix)
	} else {
		parse, err = url.Parse(cfg.ApiHost)
		if err != nil {
			return nil, errors.WrapError(errors.ErrCodeInvalidParam, "构建支付回调地址失败", err)
		}
	}
	return parse, nil
}

func existingPayment(o *entity.PaymentOrder) *public.PaymentOrderResponse {
	return &public.PaymentOrderResponse{OrderNo: o.OrderNo, TradeNo: o.TradeNo, OutTradeNo: o.OutMchTradeNo, Amount: public.Amount{Total: o.PaymentAmount, Currency: o.Currency}, Status: o.Status, RedirectURL: o.RedirectURL}
}

// checkRisk 只对未命中且无动作、或已明确批准的订单放行。数据缺失和未知动作都中止支付。
func (s *paymentService) checkRisk(ctx context.Context, req *public.PaymentOrder) error {
	if s.svc.Risk == nil {
		return errors.NewError(errors.ErrCodeSysError, "风控服务不可用")
	}
	decision, err := s.svc.Risk.Check(ctx, rules.RiskRequest{Country: req.Order.Country, Device: string(req.Device()), Merchant: req.MchNo, App: req.AppNo, OrderNo: req.Order.OrderNo, AmountMinor: req.Order.Amount.Total, Currency: req.Order.Amount.Currency, At: time.Now()})
	if err != nil || decision.Status == rules.Unknown || decision.Status == rules.Failed {
		return errors.NewError(errors.ErrCodeSysError, "风控检查未完成，请稍后重试")
	}
	if decision.Status == rules.Miss && decision.Action == nil {
		return nil
	}
	if decision.Status == rules.Hit && decision.Action != nil {
		switch decision.Action.Type {
		case "approved":
			return nil
		case "review":
			return errors.NewError(errors.ErrPayFail, "订单待人工复核，请稍后重试")
		case "deny":
			return errors.NewError(errors.ErrPayFail, "交易未通过风控检查")
		}
	}
	return errors.NewError(errors.ErrCodeSysError, "风控决策无效")
}
