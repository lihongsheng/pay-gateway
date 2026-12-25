package application

import (
	"cmp"
	"context"
	errors2 "errors"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/lihongsheng/pay-gateway/plugin/payment/config"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	"github.com/lihongsheng/pay-gateway/plugin/payment/enum"
	"github.com/lihongsheng/pay-gateway/plugin/payment/errors"
	sdk "github.com/lihongsheng/payment-sdk/enum"
	"github.com/lihongsheng/payment-sdk/enum/channel"

	"github.com/lihongsheng/pay-gateway/plugin/payment/log"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/lihongsheng/payment-sdk/enum/payment"

	"go.uber.org/zap"
)

// CashierService 收银台支付
// 1. 创建支付订单-create; 只需订单信息
// 2. 基于支付订单创建成功的支付连接，引导用户进行支付； 调用方
// 3. 用户打开支付连接，完成支付 - payment；客户端渲染界面
// 4. 获取支付结果. - query
// 5. 获取支付结果成功，则返回支付成功页面，否则返回支付失败页面. - query
type CashierService interface {
	Create(ctx context.Context, req *public.CashierCreateOrder) (*public.CashierCreateOrderResponse, error)
	Payment(ctx context.Context, req *public.CashierPaymentOrder) (*public.PaymentOrderResponse, error)
	Session(ctx context.Context, req *public.CashierQueryOrder, statusOnly bool) (*public.CashierSession, error)
	Query(ctx context.Context, req *public.CashierQueryOrder) (*public.PaymentOrderDetail, error)
}

type cashierService struct {
	appRepo          repo.ApplicationRepo
	router           domain.Router
	paymentOrderRepo repo.PaymentOrderRepo
	adapters         map[channel.Channel]repo.AggregateUser
	domainPayment    domain.PaymentService

	config config.Config
}

func NewCashierService(
	appRepo repo.ApplicationRepo,
	router domain.Router,
	paymentOrderRepo repo.PaymentOrderRepo,
	adapters map[channel.Channel]repo.AggregateUser,
	domainPayment domain.PaymentService,

	config config.Config,
) CashierService {
	return &cashierService{
		appRepo:          appRepo,
		router:           router,
		paymentOrderRepo: paymentOrderRepo,
		adapters:         adapters,
		domainPayment:    domainPayment,

		config: config,
	}
}

// DefaultCashier 包级单例
var DefaultCashier CashierService

func (s *cashierService) Query(ctx context.Context, req *public.CashierQueryOrder) (*public.PaymentOrderDetail, error) {
	_, payOrder, err := loadCashierOrder(ctx, req.Token, req.OrderNo, s.config, s.appRepo, s.paymentOrderRepo)
	if err != nil {
		return nil, err
	}
	return buildPaymentOrderDetail(payOrder), nil
}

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

func (s *cashierService) Session(ctx context.Context, req *public.CashierQueryOrder, statusOnly bool) (*public.CashierSession, error) {
	app, o, err := loadCashierOrder(ctx, req.Token, req.OrderNo, s.config, s.appRepo, s.paymentOrderRepo)
	if err != nil {
		return nil, err
	}
	result := &public.CashierSession{Merchant: app.AppName, OrderNo: o.OrderNo, Subject: o.OrderSubject, Description: o.OrderDesc,
		Amount: public.Amount{Total: o.PaymentAmount, Currency: o.Currency}, Status: o.Status, ExpiresAt: o.TimeExpire, ServerTime: time.Now().Unix(), Methods: []payment.Payment{}}
	if o.Status == payment.Status_Success {
		if u, e := url.Parse(o.RedirectURL); e == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && u.User == nil && !strings.HasSuffix(u.Path, enum.PaymentSuccessPath) {
			result.ReturnURL = o.RedirectURL
		}
	}
	if statusOnly || !o.IsRetry() || o.TimeExpire <= result.ServerTime {
		return result, nil
	}
	scores := map[payment.Payment]float64{}
	for _, method := range []payment.Payment{payment.Payment_Wechat, payment.Payment_Alipay} {
		q := public.QueryCheckoutPaymentMethod{Country: o.Country, Device: cashierDevice(method), AppNo: app.AppNo, PaymentMethod: method, PaymentProduct: payment.PaymentProduct_JSAPI}
		if account, e := cashierAccount(ctx, s.router, s.adapters, app, q, "", nil, &result.Amount); e == nil && account != nil {
			scores[method] = account.RouteScore
			result.Methods = append(result.Methods, method)
		}
	}
	slices.SortStableFunc(result.Methods, func(a, b payment.Payment) int { return cmp.Compare(scores[b], scores[a]) })
	return result, nil
}

// Hosted checkout always authorizes and confirms inside the selected wallet.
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

// A JSAPI driver also needs an OAuth adapter to resolve the wallet identity.
func cashierAccount(ctx context.Context, router domain.Router, adapters map[channel.Channel]repo.AggregateUser, app *model.Application, q public.QueryCheckoutPaymentMethod, pinned string, excluded []string, amount *public.Amount) (*entity.PaymentAccount, error) {
	if !cashierMethod(q.PaymentMethod, q.PaymentProduct) {
		return nil, errors.NewError(errors.ErrPayChannelNotSupport, "不支持的支付方式")
	}
	candidates, err := router.GetAvailablePayment(ctx, &q, app)
	if err != nil {
		return nil, err
	}
	for _, account := range candidates {
		if adapters[channel.Channel(channel.Channel_value[account.Channel])] == nil {
			excluded = append(excluded, account.AccountNo)
		}
	}
	return router.Select(ctx, app, q, pinned, excluded, amount)
}

func (s *cashierService) Create(ctx context.Context, req *public.CashierCreateOrder) (*public.CashierCreateOrderResponse, error) {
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

func (s *cashierService) genOpenUrl(req *public.CashierCreateOrder, appInfo *model.Application, token string) (string, error) {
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

func (s *cashierService) buildPaymentOrder(req *public.CashierCreateOrder, app *model.Application, token string) (*entity.PaymentOrder, error) {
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

func (s *cashierService) Payment(ctx context.Context, req *public.CashierPaymentOrder) (*public.PaymentOrderResponse, error) {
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

func (s *cashierService) buildPayment(app *model.Application, payOrder *entity.PaymentOrder, req *public.CashierPaymentOrder) *public.PaymentOrder {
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
