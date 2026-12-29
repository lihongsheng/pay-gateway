package application

import (
	"context"
	"errors"
	"time"

	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	"github.com/lihongsheng/pay-gateway/plugin/payment/enum"
	payerr "github.com/lihongsheng/pay-gateway/plugin/payment/errors"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"github.com/lihongsheng/payment-sdk/enum/payment"
)

// preparePaymentOrder 直连和聚合支付共用建单入口。只有明确查无记录才允许创建，收银台支付仍须凭令牌加载原单。
func preparePaymentOrder(ctx context.Context, orders repo.PaymentOrderRepo, req *public.PaymentOrder) (*entity.PaymentOrder, error) {
	key := public.QueryPaymentRequest{MchNo: req.MchNo, AppNo: req.AppNo, OrderNo: req.Order.OrderNo}
	order, err := orders.GetOrderWithCache(ctx, key)
	if errors.Is(err, repo.ErrNotFound) {
		order = newPaymentOrder(req)
		if err := order.Validate(); err != nil {
			return nil, err
		}
		err = orders.Save(ctx, order)
		if errors.Is(err, repo.ErrOrderChanged) {
			// 并发建单由唯一键决定归属。重新读取胜出的完整订单，交给领域层核对金额和归属。
			order, err = orders.GetOrderWithCache(ctx, key)
		}
	}
	if err != nil {
		return nil, payerr.WrapError(payerr.ErrCodeSysError, "读取或创建支付订单失败", err)
	}
	if order == nil || order.ID == 0 {
		return nil, payerr.NewError(payerr.ErrPayOrderNotExist, "订单不存在")
	}
	return order, nil
}

// newPaymentOrder 创建初始支付单。收单账号在风控和路由通过后随占单一起写入。
func newPaymentOrder(req *public.PaymentOrder) *entity.PaymentOrder {
	result := &entity.PaymentOrder{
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
