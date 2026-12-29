package application

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/lihongsheng/pay-gateway/config"
	config2 "github.com/lihongsheng/pay-gateway/plugin/payment/config"
	"net/url"
	"strings"
	"time"

	"github.com/lihongsheng/pay-gateway/plugin/payment/domain"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/event"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	"github.com/lihongsheng/pay-gateway/plugin/payment/enum"
	errors2 "github.com/lihongsheng/pay-gateway/plugin/payment/errors"

	"github.com/lihongsheng/pay-gateway/plugin/payment/log"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/lihongsheng/pay-gateway/plugin/payment/utils"
	"github.com/lihongsheng/payment-sdk/enum/channel"
	"go.uber.org/zap"
)

// 聚合扫码支付

// Aggregate 处理聚合收款码、钱包授权和聚合订单。
type Aggregate interface {
	// GetApplication 解析聚合码令牌并查询其绑定的应用，参数 appNo 实际传入令牌。
	GetApplication(ctx context.Context, appNo string) (*model.Application, error)
	// GetUserOpenID 校验账号与令牌的应用归属，再用授权码换取钱包用户标识。
	GetUserOpenID(ctx context.Context, req public.AggregateUserOpenIDRequest) (string, error)
	// GetRedirectUrl 按 basePath 区分聚合码与收银台，选择账号并生成授权跳转地址。
	GetRedirectUrl(ctx context.Context, req *public.AggregateRedirectUrlRequest, basePath string) (string, error)
	// Payment 按令牌确定应用并发起支付，notify 指定网关的渠道回调路径。
	Payment(ctx context.Context, req *public.AggregateOrder, notify string) (*public.PaymentOrderResponse, error)
	// Query 在令牌对应的应用内按商户订单号查单。
	Query(ctx context.Context, token string, orderNo string) (*public.PaymentOrderDetail, error)
	// GenQrCode 按应用编号生成聚合收款链接。
	GenQrCode(ctx context.Context, appNo string) (string, error)
	// GenTestQrCode 为指定应用和账号生成测试链接，同时返回测试订单号。
	GenTestQrCode(ctx context.Context, appNo string, accNo string) (qrLink string, orderNo string, err error)
}

type aggregateService struct {
	orders             repo.PaymentOrderRepo
	appRepo            repo.ApplicationRepo
	paymentAccountRepo repo.PaymentAccountRepo
	aggregateAdapter   map[channel.Channel]repo.AggregateUser
	eventPublisher     repo.Event
	domainPayment      domain.PaymentService
	domainRouter       domain.Router
	config             config.Config
}

func NewAggregateService(
	appRepo repo.ApplicationRepo,
	orders repo.PaymentOrderRepo,
	paymentAccountRepo repo.PaymentAccountRepo,
	aggregateAdapter map[channel.Channel]repo.AggregateUser,
	eventPublisher repo.Event,
	domainPayment domain.PaymentService,
	domainRouter domain.Router,
	config config.Config,
) Aggregate {
	return &aggregateService{
		orders:             orders,
		appRepo:            appRepo,
		paymentAccountRepo: paymentAccountRepo,
		aggregateAdapter:   aggregateAdapter,
		eventPublisher:     eventPublisher,
		domainPayment:      domainPayment,
		domainRouter:       domainRouter,
		config:             config,
	}
}

// GenTestQrCode 聚合支付测试二维码
func (a *aggregateService) GenTestQrCode(ctx context.Context, appNo string, accNo string) (qrLink string, orderNo string, err error) {
	l := log.WithCtx(ctx)
	appInfo, err := a.appRepo.GetByAppNoFormCache(ctx, appNo)
	if err != nil {
		l.Error("AggregatePayment", zap.Error(err), zap.String("aggregateToken.AppNo", appNo))
		return "", "", errors2.NewError(errors2.ErrCodeInvalidParam, "token无效")
	}
	token, err := genAggregateToken(dto.AggregateToken{
		AppNo: appInfo.AppNo,
	}, a.config.Plugin.PaymentConfig)
	if err != nil {
		return "", "", errors2.NewError(errors2.ErrCodeInvalidParam, "token无效")
	}
	orderNo = fmt.Sprintf("PT%d%s%s", time.Now().UnixMilli(), utils.GenRandNumToStr(), utils.HashCrc(token, 4))
	u, err := getWebBaseUrl(appInfo, a.config.Plugin.PaymentConfig)
	if err != nil {
		return "", "", errors2.WrapError(errors2.ErrCodeInvalidParam, "web域名格式错误:", err)
	}
	u = u.JoinPath(enum.PaymentTestPath)
	query := url.Values{}
	query.Add("action_token", token)
	query.Add("action", enum.H5ActionHub)
	query.Add("account_no", accNo)
	query.Add("order_no", orderNo)
	u.RawQuery = query.Encode()
	return u.String(), orderNo, nil
}

// GenQrCode 聚合支付二维码
func (a *aggregateService) GenQrCode(ctx context.Context, appNo string) (string, error) {
	l := log.WithCtx(ctx)
	appInfo, err := a.appRepo.GetByAppNoFormCache(ctx, appNo)
	if err != nil {
		l.Error("AggregatePayment", zap.Error(err), zap.String("aggregateToken.AppNo", appNo))
		return "", errors2.NewError(errors2.ErrCodeInvalidParam, "token无效")
	}
	u, err := getWebBaseUrl(appInfo, a.config.Plugin.PaymentConfig)
	if err != nil {
		return "", errors2.WrapError(errors2.ErrCodeInvalidParam, "web域名格式错误:", err)
	}
	u = u.JoinPath(enum.PaymentBaseIndexPath)
	query := url.Values{}
	token, err := genAggregateToken(dto.AggregateToken{
		AppNo: appInfo.AppNo,
	}, a.config.Plugin.PaymentConfig)
	if err != nil {
		return "", errors2.NewError(errors2.ErrCodeInvalidParam, "token无效")
	}
	query.Add("action_token", token)
	query.Add("action", enum.H5ActionHub)
	u.RawQuery = query.Encode()
	return u.String(), nil
}

func (a *aggregateService) GetApplication(ctx context.Context, token string) (*model.Application, error) {
	l := log.WithCtx(ctx)
	aggregateToken, err := getAggregateToken(token, a.config.Plugin.PaymentConfig)
	if err != nil || aggregateToken.OrderNo != "" {
		return nil, errors2.NewError(errors2.ErrCodeInvalidParam, "token无效")
	}
	app, err := a.appRepo.GetByAppNoFormCache(ctx, aggregateToken.AppNo)
	if err != nil {
		l.Error("GetApplication", zap.Error(err), zap.String("accountNo", aggregateToken.AppNo))
		return nil, errors2.NewError(errors2.ErrCodeInvalidParam, "无效应用")
	}
	return app, nil
}

func (a *aggregateService) GetUserOpenID(ctx context.Context, req public.AggregateUserOpenIDRequest) (string, error) {
	if err := req.Validate(); err != nil {
		return "", err
	}
	l := log.WithCtx(ctx)
	aggregateToken, err := getAggregateToken(req.Token, a.config.Plugin.PaymentConfig)
	if err != nil {
		return "", errors2.NewError(errors2.ErrCodeInvalidParam, "token无效")
	}
	accountDetail, err := a.paymentAccountRepo.GetByAccountNoFormCache(ctx, req.AccountNo)
	if err != nil {
		l.Error("GetApplication", zap.Error(err), zap.String("accountNo", req.AccountNo))
		return "", errors2.NewError(errors2.ErrCodeInvalidParam, "无效支付账号")
	}
	// 用户授权码对应具体账号，交换用户标识前必须确认账号属于令牌指定的应用。
	if aggregateToken.AppNo != accountDetail.AppNo {
		return "", errors2.NewError(errors2.ErrCodeInvalidParam, "无效应用")
	}
	app, err := a.appRepo.GetByAppNoFormCache(ctx, accountDetail.AppNo)
	if err != nil {
		l.Error("GetApplication", zap.Error(err), zap.String("app_no", accountDetail.AppNo))
		return "", errors2.NewError(errors2.ErrCodeInvalidParam, "无效应用")
	}
	agg, ok := a.aggregateAdapter[channel.Channel(channel.Channel_value[accountDetail.Channel])]
	if ok {
		openid, err := agg.GetUserOpenID(ctx, req.AuthCode, accountDetail, app, req.PaymentMethod)
		if err != nil {
			// 将渠道返回的用户限制交给事件消费者处理，供后续账号筛选使用。
			if errors2.IsUserLimitError(err) {
				e := a.eventPublisher.Publish(ctx, &event.UserLoginLimitEvent{
					AppNo:     app.AppNo,
					UserLimit: true,
					AccountNo: req.AccountNo,
					CreateAt:  time.Now(),
				}, a.config.Plugin.PaymentConfig.Topic.UserLimit)
				if e != nil {
					l.Error("GetUserOpenIDPublish", zap.Error(e), zap.String("app_no", app.AppNo))
				}
			}
			l.Error("GetUserOpenID", zap.Error(err))
			return "", err
		}
		return openid, nil
	}
	return "", errors2.NewError(errors2.ErrCodeInvalidParam, "不支持的支付渠道")
}

func (a *aggregateService) GetRedirectUrl(ctx context.Context, req *public.AggregateRedirectUrlRequest, basePath string) (string, error) {
	l := log.WithCtx(ctx)

	if err := req.Validate(); err != nil {
		return "", err
	}
	if a.config.Env.IsTest() && req.FilterAccountNo == "" && req.OrderNo == "T1772159917" {
		req.FilterAccountNo = "P4966c7e946c00,P6b5e44d8e7c00"
	}
	if a.config.Env.IsTest() && req.FilterAccountNo == "" && req.OrderNo == "T17721599111" {
		req.FilterAccountNo = "P4966c7e946c00"
	}
	var appInfo *model.Application
	var amount *public.Amount
	var err error
	// 收银台链接绑定订单，金额和国家取自已校验的订单。普通聚合码此时只有应用信息。
	if basePath == enum.CashierPayment {
		var order *entity.PaymentOrder
		appInfo, order, err = loadCashierOrder(ctx, req.Token, req.OrderNo, a.config.Plugin.PaymentConfig, a.appRepo, a.orders)
		if err != nil {
			return "", err
		}
		if !order.IsRetry() || order.TimeExpire <= time.Now().Unix() {
			return "", errors2.NewError(errors2.ErrCodeInvalidParam, "订单不可支付")
		}
		req.Country = order.Country
		req.Device = cashierDevice(req.PaymentMethod)
		amount = &public.Amount{Total: order.PaymentAmount, Currency: order.Currency}
	} else {
		appInfo, err = a.GetApplication(ctx, req.Token)
		if err != nil {
			return "", err
		}
	}
	account, err := a.getAccount(ctx, req, appInfo, amount)
	if err != nil {
		return "", err
	}
	u, err := a.buildRedirectUrl(ctx, req, appInfo, account, basePath)
	if err != nil {
		l.Error("GetRedirectUrl", zap.Error(err), zap.String("app_no", appInfo.AppNo))
		return "", err
	}
	return u, nil
}

func (a *aggregateService) getAccount(ctx context.Context, req *public.AggregateRedirectUrlRequest, app *model.Application, amount *public.Amount) (*entity.PaymentAccount, error) {
	var excluded []string
	if req.FilterAccountNo != "" {
		excluded = strings.Split(req.FilterAccountNo, ",")
	}
	q := public.QueryCheckoutPaymentMethod{Country: req.Country, AppNo: app.AppNo, PaymentMethod: req.PaymentMethod, PaymentProduct: req.PaymentProduct, Device: req.Device}
	// 有订单金额时走收银台账号筛选，额外排除无法完成钱包授权的渠道。
	if amount != nil {
		return cashierAccount(ctx, a.domainRouter, a.aggregateAdapter, app, q, domain.RouteOptions{Pinned: req.AccountNo, Excluded: excluded, Amount: amount})
	}
	return a.domainRouter.Select(ctx, app, q, domain.RouteOptions{Pinned: req.AccountNo, Excluded: excluded})
}

func (a *aggregateService) buildRedirectUrl(ctx context.Context, req *public.AggregateRedirectUrlRequest, app *model.Application, accountDetail *entity.PaymentAccount, basePath string) (string, error) {
	callbackUrl := ""
	u, err := getWebBaseUrl(app, a.config.Plugin.PaymentConfig)
	if err != nil {
		return "", errors2.WrapError(errors2.ErrCodeInvalidParam, "web域名格式错误:", err)
	}
	// u = u.JoinPath(enum.PaymentBaseIndexPath)
	u = u.JoinPath(basePath)
	query := u.Query()
	query.Add(enum.H5Action, enum.H5ActionAuth)
	query.Add(enum.H5ActionToken, req.Token)
	query.Add("account_no", accountDetail.AccountNo)
	if req.OrderNo != "" {
		query.Add("order_no", req.OrderNo)
	}
	if basePath != enum.CashierPayment && req.Country != "" {
		query.Set("country", req.Country)
	}
	if len(req.FilterAccountNo) > 0 {
		query.Add("filter_account_no", req.FilterAccountNo)
	}
	u.RawQuery = query.Encode()
	callbackUrl = u.String()
	agg, ok := a.aggregateAdapter[channel.Channel(channel.Channel_value[accountDetail.Channel])]
	if ok {
		return agg.RedirectUrl(ctx, callbackUrl, accountDetail, req.PaymentMethod)
	}
	return "", errors2.NewError(errors2.ErrCodeInvalidParam, "不支持的支付渠道")
}

func (a *aggregateService) Payment(ctx context.Context, req *public.AggregateOrder, notify string) (*public.PaymentOrderResponse, error) {
	l := log.WithCtx(ctx)

	if err := req.Validate(); err != nil {
		return nil, err
	}
	aggregateToken, err := getAggregateToken(req.Token, a.config.Plugin.PaymentConfig)
	// 通用聚合码可创建新订单，绑定了订单号的令牌只能用于对应的收银台订单。
	if err != nil || aggregateToken.OrderNo != "" {
		return nil, errors2.NewError(errors2.ErrCodeInvalidParam, "token无效")
	}
	appInfo, err := a.appRepo.GetByAppNoFormCache(ctx, aggregateToken.AppNo)
	if err != nil {
		l.Error("AggregatePayment", zap.Error(err), zap.String("aggregateToken.AppNo", aggregateToken.AppNo))
		return nil, errors2.NewError(errors2.ErrCodeInvalidParam, "token无效")
	}
	order, err := a.buildPayment(appInfo, req)
	if err != nil {
		l.Error("AggregatePayment", zap.Error(err))
		return nil, err
	}
	r, _, err := a.domainPayment.Payment(ctx, nil, order, appInfo, func(account *entity.PaymentAccount) (string, error) {
		return getSelfCallbackUrl(appInfo, account, order.Order.OrderNo, notify, a.config.Plugin.PaymentConfig)
	})
	if err != nil {
		l.Error("AggregatePayment", zap.Error(err))
		return nil, err
	}
	return r, nil
}

func (a *aggregateService) buildPayment(app *model.Application, req *public.AggregateOrder) (*public.PaymentOrder, error) {
	r := &public.PaymentOrder{
		Order: public.Order{
			Country: req.Country,
			OrderNo: req.OrderNo,
			Amount: public.Amount{
				Total:    req.Amount,
				Currency: "CNY",
			},
			Subject:  app.PaymentTitle,
			Desc:     app.PaymentTitle,
			CreateAt: time.Now(),
		},
		Payer: public.Payer{
			OpenID: req.OpenID,
		},
		RedirectUrl:    "",
		TimeExpire:     time.Now().Add(enum.DefaultExpireTime).Unix(),
		NotifyUrl:      "",
		PassBackParams: "",
		AlipayExtra:    nil,
		PaymentMethod:  req.PaymentMethod,
		PaymentProduct: req.PaymentProduct,
		SceneInfo:      &public.SceneInfo{Device: req.Device},
		AccountNo:      req.AccountNo,
		AppNo:          app.AppNo,
		MchNo:          app.MchNo,
		RequestID:      req.RequestID,
	}
	u, err := getNotifyUrl(app, a.config.Plugin.PaymentConfig)
	if err != nil {
		return nil, err
	}
	u = u.JoinPath(enum.PaymentSuccessPath)
	query := u.Query()
	query.Add(enum.H5ActionToken, req.Token)
	query.Add("order_no", req.OrderNo)
	u.RawQuery = query.Encode()
	r.RedirectUrl = u.String()
	return r, nil
}

func (a *aggregateService) Query(ctx context.Context, token string, orderNo string) (*public.PaymentOrderDetail, error) {
	l := log.WithCtx(ctx)
	aggregateToken, err := getAggregateToken(token, a.config.Plugin.PaymentConfig)
	if err != nil || (aggregateToken.OrderNo != "" && aggregateToken.OrderNo != orderNo) {
		return nil, errors2.NewError(errors2.ErrCodeInvalidParam, "token无效")
	}
	appInfo, err := a.appRepo.GetByAppNoFormCache(ctx, aggregateToken.AppNo)
	if err != nil {
		l.Error("AggregatePaymentQuery", zap.Error(err), zap.String("aggregateToken.AppNo", aggregateToken.AppNo), zap.String("orderNo", orderNo))
		return nil, errors2.NewError(errors2.ErrCodeInvalidParam, "token无效")
	}
	order, err := a.domainPayment.Query(ctx, &public.QueryPaymentRequest{
		OrderNo: orderNo,
		AppNo:   appInfo.AppNo,
		TradeNo: "",
		MchNo:   appInfo.MchNo,
	}, appInfo)
	if err != nil {
		l.Error("AggregatePaymentQuery", zap.Error(err), zap.Any("req", orderNo))
		return nil, err
	}
	return buildPaymentOrderDetail(order), nil
}

func getAggregateToken(token string, cfg config2.Config) (*dto.AggregateToken, error) {
	var aggregateToken *dto.AggregateToken
	str, err := utils.AesGCMDecryptHex(token, []byte(cfg.Salt))
	if err != nil {
		return nil, errors2.NewError(errors2.ErrCodeInvalidParam, "token无效")
	}
	err = json.Unmarshal([]byte(str), &aggregateToken)
	if err != nil || aggregateToken == nil || aggregateToken.AppNo == "" {
		return nil, errors2.NewError(errors2.ErrCodeInvalidParam, "token无效")
	}
	return aggregateToken, nil
}

func genAggregateToken(req dto.AggregateToken, cfg config2.Config) (string, error) {
	by, _ := json.Marshal(req)
	str, err := utils.AesGCMEncryptHex(by, []byte(cfg.Salt))
	if err != nil {
		return "", errors2.NewError(errors2.ErrCodeInvalidParam, "token无效")
	}
	return str, nil
}

func getNotifyUrl(appInfo *model.Application, cfg config2.Config) (*url.URL, error) {
	var parse *url.URL
	var err error
	if appInfo.IsCustomerDomain == 1 && appInfo.CustomerDomain != "" {
		parse, err = url.Parse(appInfo.CustomerDomain)
		if err != nil {
			return nil, errors2.WrapError(errors2.ErrCodeInvalidParam, "构建支付回调地址失败", err)
		}
		parse = parse.JoinPath(cfg.ProxyNotifyPrefix)
	} else {
		parse, err = url.Parse(cfg.ApiHost)
		if err != nil {
			return nil, errors2.WrapError(errors2.ErrCodeInvalidParam, "构建支付回调地址失败", err)
		}
	}
	return parse, nil
}

func getSelfCallbackUrl(appInfo *model.Application, account *entity.PaymentAccount, orderNO string, notify string, cfg config2.Config) (string, error) {
	parse, err := getNotifyUrl(appInfo, cfg)
	if err != nil {
		return "", err
	}
	if notify == "" {
		notify = enum.PaymentNotify
	}
	path := fmt.Sprintf(notify, account.Channel, appInfo.MchNo, appInfo.AppNo, orderNO)
	parse = parse.JoinPath(path)
	return parse.String(), nil
}

func getWebBaseUrl(app *model.Application, config config2.Config) (*url.URL, error) {
	if config.WebHost == "" {
		return nil, errors2.NewError(errors2.ErrCodeInvalidParam, "未配置web域名")
	}
	u, err := url.Parse(config.WebHost)
	if err != nil {
		return nil, errors2.NewError(errors2.ErrCodeInvalidParam, fmt.Sprintf("web域名格式错误: %s", err.Error()))
	}
	if app.IsCustomerDomain == enum.CustomerDomainStatus_Enable {
		u, err = url.Parse(app.CustomerDomain)
		if err != nil {
			return nil, errors2.WrapError(errors2.ErrCodeInvalidParam, "web域名格式错误:", err)
		}
		u = u.JoinPath(config.ProxyNotifyPrefix)
	}
	return u, nil
}
