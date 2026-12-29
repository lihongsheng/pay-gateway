package application

import (
	"context"
	errors2 "errors"
	"net/url"
	"strings"
	"time"

	"github.com/lihongsheng/pay-gateway/plugin/payment/config"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	"github.com/lihongsheng/pay-gateway/plugin/payment/enum"
	"github.com/lihongsheng/pay-gateway/plugin/payment/errors"
	"github.com/lihongsheng/pay-gateway/plugin/payment/log"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/lihongsheng/pay-gateway/shared/checkout"
	sdk "github.com/lihongsheng/payment-sdk/enum"
	"github.com/lihongsheng/payment-sdk/enum/channel"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"go.uber.org/zap"
)

// CheckoutService 处理商户签名建单和收银台所需的订单查询、支付操作。
type CheckoutService interface {
	// Create 处理验签后的建单请求，返回收银台链接及订单有效期。
	Create(ctx context.Context, req *public.CashierCreateOrder) (*public.CashierCreateOrderResponse, error)
	// Payment 核对令牌和订单，按所选钱包提交支付或返回已确认的结果。
	Payment(ctx context.Context, req *public.CashierPaymentOrder) (*public.PaymentOrderResponse, error)
	// Snapshot 返回已校验的订单摘要，statusOnly 为真时跳过钱包选路。
	Snapshot(ctx context.Context, req *public.CashierQueryOrder, statusOnly bool) (*checkout.Snapshot, error)
	// Query 用令牌和商户订单号查询收银台订单详情。
	Query(ctx context.Context, req *public.CashierQueryOrder) (*public.PaymentOrderDetail, error)
}

type checkoutService struct {
	appRepo          repo.ApplicationRepo
	router           domain.Router
	paymentOrderRepo repo.PaymentOrderRepo
	adapters         map[channel.Channel]repo.AggregateUser
	domainPayment    domain.PaymentService
	config           config.Config
}

func NewCheckoutService(
	appRepo repo.ApplicationRepo,
	router domain.Router,
	paymentOrderRepo repo.PaymentOrderRepo,
	adapters map[channel.Channel]repo.AggregateUser,
	domainPayment domain.PaymentService,
	config config.Config,
) CheckoutService {
	return &checkoutService{
		appRepo:          appRepo,
		router:           router,
		paymentOrderRepo: paymentOrderRepo,
		adapters:         adapters,
		domainPayment:    domainPayment,
		config:           config,
	}
}

func (s *checkoutService) Query(ctx context.Context, req *public.CashierQueryOrder) (*public.PaymentOrderDetail, error) {
	_, payOrder, err := loadCashierOrder(ctx, req.Token, req.OrderNo, s.config, s.appRepo, s.paymentOrderRepo)
	if err != nil {
		return nil, err
	}
	return buildPaymentOrderDetail(payOrder), nil
}

// loadCashierOrder 先核对令牌绑定的订单号，再由应用确定商户，最后检查查回的订单归属。
func loadCashierOrder(ctx context.Context, token, no string, cfg config.Config, apps repo.ApplicationRepo, orders repo.PaymentOrderRepo) (*model.Application, *entity.PaymentOrder, error) {
	claims, err := getAggregateToken(token, cfg)
	if err != nil || no == "" || claims.OrderNo != no {
		return nil, nil, errors.NewError(errors.ErrCodeInvalidParam, "收银台链接无效")
	}
	app, err := apps.GetByAppNoFormCache(ctx, claims.AppNo)
	if err != nil || app == nil || app.AppNo != claims.AppNo {
		return nil, nil, errors.NewError(errors.ErrCodeInvalidParam, "应用无效")
	}
	order, err := orders.GetOrderWithCache(ctx, public.QueryPaymentRequest{OrderNo: no, AppNo: app.AppNo, MchNo: app.MchNo})
	if err != nil && !errors2.Is(err, repo.ErrNotFound) {
		return nil, nil, errors.WrapError(errors.ErrCodeSysError, "查询订单失败", err)
	}
	if order == nil || order.OrderNo != no || order.AppNo != app.AppNo || order.MchNo != app.MchNo {
		return nil, nil, errors.NewError(errors.ErrPayOrderNotExist, "订单不存在")
	}
	return app, order, nil
}

func (s *checkoutService) Snapshot(ctx context.Context, req *public.CashierQueryOrder, statusOnly bool) (*checkout.Snapshot, error) {
	app, o, err := loadCashierOrder(ctx, req.Token, req.OrderNo, s.config, s.appRepo, s.paymentOrderRepo)
	if err != nil {
		return nil, err
	}
	result := &checkout.Snapshot{
		MerchantNo: app.MchNo, AppNo: app.AppNo,
		Summary: checkout.Summary{
			Merchant: app.AppName, OrderNo: o.OrderNo, Subject: o.OrderSubject, Description: o.OrderDesc,
			Amount: checkout.Amount{Total: o.PaymentAmount, Currency: o.Currency},
			Status: o.Status, ExpiresAt: o.TimeExpire, ServerTime: time.Now().Unix(),
		},
	}
	// 成功后才允许返回跳转地址，并排除带用户信息的地址和会跳回收银台成功页的路径。
	if o.Status == payment.Status_Success {
		if u, e := url.Parse(o.RedirectURL); e == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && u.User == nil && !strings.HasSuffix(u.Path, enum.PaymentSuccessPath) {
			result.ReturnURL = o.RedirectURL
		}
	}
	// 轮询、过期和不可再次支付的订单只返回摘要，省去钱包枚举和账号路由。
	if statusOnly || !o.IsRetry() || o.TimeExpire <= result.ServerTime {
		return result, nil
	}
	amount := public.Amount(result.Amount)
	for _, method := range []payment.Payment{payment.Payment_Wechat, payment.Payment_Alipay} {
		q := public.QueryCheckoutPaymentMethod{Country: o.Country, Device: cashierDevice(method), AppNo: app.AppNo, PaymentMethod: method, PaymentProduct: payment.PaymentProduct_JSAPI}
		if account, e := cashierAccount(ctx, s.router, s.adapters, app, q, domain.RouteOptions{Amount: &amount, DisplayOnly: true}); e == nil && account != nil {
			result.Wallets = append(result.Wallets, checkout.Wallet{Method: method, Score: account.RouteScore})
		}
	}
	return result, nil
}

// cashierDevice 按所选钱包确定授权和确认支付时使用的设备类型。
func cashierDevice(method payment.Payment) sdk.Device {
	switch method {
	case payment.Payment_Wechat:
		return sdk.Device_Wechat
	case payment.Payment_Alipay:
		return sdk.Device_Alipay
	}
	return ""
}

func cashierMethod(method payment.Payment, product payment.PaymentProduct) bool {
	return product == payment.PaymentProduct_JSAPI && (method == payment.Payment_Wechat || method == payment.Payment_Alipay)
}

// cashierAccount 要求账号同时具备 JSAPI 支付能力和获取钱包用户身份的 OAuth 适配器。
func cashierAccount(ctx context.Context, router domain.Router, adapters map[channel.Channel]repo.AggregateUser, app *model.Application, q public.QueryCheckoutPaymentMethod, opts domain.RouteOptions) (*entity.PaymentAccount, error) {
	if !cashierMethod(q.PaymentMethod, q.PaymentProduct) {
		return nil, errors.NewError(errors.ErrPayChannelNotSupport, "不支持的支付方式")
	}
	candidates, err := router.GetAvailablePayment(ctx, &q, app)
	if err != nil {
		return nil, err
	}
	// 缺少钱包授权适配器的渠道无法完成收银台流程，在路由前加入排除列表。
	for _, account := range candidates {
		if adapters[channel.Channel(channel.Channel_value[account.Channel])] == nil {
			opts.Excluded = append(opts.Excluded, account.AccountNo)
		}
	}
	return router.Select(ctx, app, q, opts)
}

func (s *checkoutService) Create(ctx context.Context, req *public.CashierCreateOrder) (*public.CashierCreateOrderResponse, error) {
	l := log.WithCtx(ctx)
	l.Info("CashierCreate", zap.String("order_no", req.Order.OrderNo))
	if err := req.Validate(); err != nil {
		return nil, err
	}
	appInfo, err := getAppInfoFromCtx(ctx, req.AppNo, s.appRepo)
	if err != nil {
		l.Error("CashierPayment get app info fail", zap.Error(err), zap.String("app_no", req.AppNo))
		return nil, err
	}
	req.MchNo = appInfo.MchNo
	// 4. 幂等校验：检查订单是否已存在
	payOrder, err := s.paymentOrderRepo.GetOrderWithCache(ctx, public.QueryPaymentRequest{
		OrderNo: req.Order.OrderNo,
		AppNo:   req.AppNo,
		MchNo:   req.MchNo,
	})
	if err != nil && !errors2.Is(err, repo.ErrNotFound) {
		l.Error("CashierCreateFail", zap.Error(err), zap.Any("order", req.Order))
		return nil, errors.WrapError(errors.ErrCodeSysError, "查询订单失败", err)
	}
	if payOrder != nil && (payOrder.PaymentAmount != req.Order.Amount.Total || payOrder.Currency != req.Order.Amount.Currency || payOrder.Country != req.Order.Country) {
		return nil, errors.NewError(errors.ErrPayAmountErr, "金额、币种或账单国家不匹配")
	}
	token, err := genAggregateToken(dto.AggregateToken{
		OrderNo: req.Order.OrderNo,
		AppNo:   appInfo.AppNo,
	}, s.config)
	if err != nil {
		return nil, errors.NewError(errors.ErrCodeInvalidParam, "token无效")
	}
	openUrl, err := s.genOpenUrl(req, appInfo, token)
	if err != nil {
		return nil, errors.WrapError(errors.ErrCodeSysError, "生成支付连接失败", err)
	}
	if payOrder == nil {
		payOrder, err = s.buildPaymentOrder(req, appInfo, token)
		if err != nil {
			l.Error("CashierCreateFail", zap.Error(err), zap.Any("order", req.Order))
			return nil, errors.WrapError(errors.ErrCodeSysError, "创建订单失败", err)
		}
		err = s.paymentOrderRepo.Save(ctx, payOrder)
		if err != nil {
			// 并发创建失败时重新读单，只有交易要素相同才能复用已有交易号和过期时间。
			existing, readErr := s.paymentOrderRepo.GetModel(ctx, public.QueryPaymentRequest{MchNo: req.MchNo, AppNo: req.AppNo, OrderNo: req.Order.OrderNo}, nil)
			if readErr != nil || existing.PaymentAmount != req.Order.Amount.Total || existing.Currency != req.Order.Amount.Currency || existing.Country != req.Order.Country {
				return nil, errors.WrapError(errors.ErrCodeSysError, "创建订单失败", err)
			}
			payOrder.ID = existing.ID
			payOrder.TradeNo = existing.TradeNo
			payOrder.Status = payment.Status(existing.Status)
			payOrder.TimeExpire = existing.TimeExpire
		}
	}
	exT := time.Unix(payOrder.TimeExpire, 0)
	return &public.CashierCreateOrderResponse{
		OrderNo: payOrder.OrderNo,
		OpenURL: openUrl,
		Amount: public.Amount{
			Total:    payOrder.PaymentAmount,
			Currency: payOrder.Currency,
		},
		OrderExpireTime: exT,
		TradeNo:         payOrder.TradeNo,
		Status:          payment.Status(payOrder.Status),
	}, nil
}

func (s *checkoutService) genOpenUrl(req *public.CashierCreateOrder, appInfo *model.Application, token string) (string, error) {
	u, err := getWebBaseUrl(appInfo, s.config)
	if err != nil {
		return "", err
	}
	u = u.JoinPath(enum.CashierPayment)
	query := url.Values{}
	query.Add("action_token", token)
	query.Add("action", enum.H5ActionHub)
	query.Add("order_no", req.Order.OrderNo)
	u.RawQuery = query.Encode()
	return u.String(), nil
}

func (s *checkoutService) buildPaymentOrder(req *public.CashierCreateOrder, app *model.Application, token string) (*entity.PaymentOrder, error) {
	result := &entity.PaymentOrder{
		PaymentAccountNo:     "",
		AppNo:                req.AppNo,
		MchNo:                req.MchNo,
		OrderSubject:         req.Order.Subject,
		Country:              req.Order.Country,
		PaymentMethod:        0,
		PaymentProduct:       0,
		OrderNo:              req.Order.OrderNo,
		OutMchTradeNo:        "",
		Device:               "",
		System:               "",
		OrderAmount:          req.Order.Amount.Total,
		PaymentAmount:        req.Order.Amount.Total,
		UserPaymentAmount:    0,
		Currency:             req.Order.Amount.Currency,
		Status:               payment.Status_Created,
		StatusFrom:           enum.StatusFromAPI,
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
		UserOpenid:           "",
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
	if result.RedirectURL == "" {
		u, err := getNotifyUrl(app, s.config)
		if err != nil {
			return nil, err
		}
		u = u.JoinPath(enum.PaymentSuccessPath)
		query := u.Query()
		query.Add(enum.H5ActionToken, token)
		query.Add("order_no", req.Order.OrderNo)
		u.RawQuery = query.Encode()
		result.RedirectURL = u.String()
	}
	return result, nil
}

func (s *checkoutService) Payment(ctx context.Context, req *public.CashierPaymentOrder) (*public.PaymentOrderResponse, error) {
	l := log.WithCtx(ctx)
	l.Info("CashierPayment", zap.String("order_no", req.OrderNo))
	if err := req.Validate(); err != nil {
		return nil, err
	}
	appInfo, payOrder, err := loadCashierOrder(ctx, req.Token, req.OrderNo, s.config, s.appRepo, s.paymentOrderRepo)
	if err != nil {
		return nil, err
	}
	if payOrder.IsRetry() && payOrder.TimeExpire <= time.Now().Unix() {
		return nil, errors.NewError(errors.ErrCodeInvalidParam, "订单已过期")
	}
	if !cashierMethod(req.PaymentMethod, req.PaymentProduct) {
		return nil, errors.NewError(errors.ErrPayChannelNotSupport, "不支持的支付方式")
	}
	if payOrder.IsConfirmed() {
		return &public.PaymentOrderResponse{
			OrderNo:    payOrder.OrderNo,
			TradeNo:    payOrder.TradeNo,
			Status:     payment.Status(payOrder.Status),
			OutTradeNo: payOrder.OutMchTradeNo,
			Amount: public.Amount{
				Total:    payOrder.PaymentAmount,
				Currency: payOrder.Currency,
			},
			RedirectURL: payOrder.RedirectURL,
		}, nil
	}
	// 实际支付重新经过领域层风控和选路，不能把展示钱包时的可用性当作支付授权。
	result, _, err := s.domainPayment.Payment(ctx, payOrder, s.buildPayment(appInfo, payOrder, req), appInfo, func(account *entity.PaymentAccount) (string, error) {
		if s.adapters[channel.Channel(channel.Channel_value[account.Channel])] == nil {
			return "", errors.NewError(errors.ErrPayChannelNotSupport, "不支持的支付渠道")
		}
		return getSelfCallbackUrl(appInfo, account, req.OrderNo, enum.PaymentNotify, s.config)
	})
	if err != nil {
		l.Error("cashierPayment", zap.Error(err), zap.String("order_no", req.OrderNo))
		return nil, err
	}
	return result, nil
}

func (s *checkoutService) buildPayment(app *model.Application, payOrder *entity.PaymentOrder, req *public.CashierPaymentOrder) *public.PaymentOrder {
	scene := public.SceneInfo{}
	if req.SceneInfo != nil {
		scene = *req.SceneInfo
	}
	scene.Device = cashierDevice(req.PaymentMethod)
	r := &public.PaymentOrder{
		Order: public.Order{
			Country: payOrder.Country,
			OrderNo: req.OrderNo,
			Amount: public.Amount{
				Total:    payOrder.PaymentAmount,
				Currency: payOrder.Currency,
			},
			Subject:  payOrder.OrderSubject,
			Desc:     payOrder.OrderDesc,
			CreateAt: time.Now(),
		},
		Payer: public.Payer{
			OpenID: req.OpenId,
		},
		RedirectUrl:    payOrder.RedirectURL,
		TimeExpire:     payOrder.TimeExpire,
		NotifyUrl:      payOrder.NotifyURL,
		PassBackParams: payOrder.ExtParam,
		AlipayExtra:    req.AlipayExtra,
		PaymentMethod:  req.PaymentMethod,
		PaymentProduct: req.PaymentProduct,
		SceneInfo:      &scene,
		AccountNo:      req.AccountNo,
		AppNo:          app.AppNo,
		MchNo:          app.MchNo,
		RequestID:      req.RequestID,
	}
	return r
}
