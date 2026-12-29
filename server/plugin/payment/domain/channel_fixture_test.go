package domain

import (
	"context"
	"net/http"

	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/lihongsheng/payment-sdk/config"
	"github.com/lihongsheng/payment-sdk/driver/dto"
	"github.com/lihongsheng/payment-sdk/driver/iface"
	"github.com/lihongsheng/payment-sdk/enum/channel"
	"github.com/lihongsheng/payment-sdk/enum/payment"
)

// paymentStore 只实现当前场景需要的仓储方法，未配置的调用会立即暴露意外依赖。
type paymentStore struct {
	repo.PaymentOrderRepo
	order                          *entity.PaymentOrder
	readErr, reserveErr, updateErr error
	winner                         *model.PaymentOrder
	reservations, updates          int
	previous                       payment.Status
	changes                        map[string]any
}

func (s *paymentStore) GetOrderWithCache(context.Context, public.QueryPaymentRequest) (*entity.PaymentOrder, error) {
	if s.readErr != nil {
		return nil, s.readErr
	}
	if s.order == nil {
		return nil, repo.ErrNotFound
	}
	copy := *s.order
	return &copy, nil
}

func (s *paymentStore) Reserve(_ context.Context, o *entity.PaymentOrder) error {
	s.reservations++
	if s.reserveErr == nil {
		o.Status = payment.Status_Pending
	}
	return s.reserveErr
}

func (s *paymentStore) GetModel(context.Context, public.QueryPaymentRequest, []payment.Status) (*model.PaymentOrder, error) {
	if s.winner == nil {
		return nil, repo.ErrNotFound
	}
	return s.winner, nil
}

func (s *paymentStore) UpdateStatus(_ context.Context, _ *entity.PaymentOrder, old payment.Status, changes map[string]any) error {
	s.updates++
	s.previous, s.changes = old, changes
	return s.updateErr
}

type accountPort struct {
	repo.PaymentAccountRepo
	Router
	account *entity.PaymentAccount
	err     error
}

func (a accountPort) GetByAccountNoFormCache(context.Context, string) (*entity.PaymentAccount, error) {
	return a.account, a.err
}

func (a accountPort) Select(context.Context, *model.Application, public.QueryCheckoutPaymentMethod, RouteOptions) (*entity.PaymentAccount, error) {
	return a.account, a.err
}

type channelPort struct {
	repo.Channels
	pay    *paymentDriver
	refund *refundDriver
	err    error
}

func (c channelPort) Payment(channel.Channel, ...config.Option) (iface.Pay, error) {
	return c.pay, c.err
}

func (c channelPort) Refund(channel.Channel, ...config.Option) (iface.Refund, error) {
	return c.refund, c.err
}

type paymentDriver struct {
	request  *dto.PayOrder
	response *dto.PayResponse
	query    *dto.PayDetail
	callback *dto.CallbackPayDetail
	closed   string
	err      error
}

func (d *paymentDriver) Complete(context.Context, *dto.PayOrder) (*dto.PayResponse, error) {
	panic("unexpected Complete")
}

func (d *paymentDriver) Pay(_ context.Context, q *dto.PayOrder) (*dto.PayResponse, error) {
	d.request = q
	return d.response, d.err
}

func (d *paymentDriver) Query(context.Context, dto.Query) (*dto.PayDetail, error) {
	return d.query, d.err
}

func (d *paymentDriver) Callback(context.Context, *http.Request) (*dto.CallbackPayDetail, error) {
	return d.callback, d.err
}

func (d *paymentDriver) Close(_ context.Context, q dto.CloseQuery) error {
	d.closed = q.OrderNo
	return d.err
}

type refundDriver struct {
	request  *dto.RefundRequest
	response *dto.RefundDetail
	callback *dto.CallbackRefundDetail
	err      error
}

func (d *refundDriver) IsSupportCallback() bool { return true }

func (d *refundDriver) Refund(_ context.Context, q *dto.RefundRequest) (*dto.RefundDetail, error) {
	d.request = q
	return d.response, d.err
}

func (d *refundDriver) Query(context.Context, dto.RefundQuery) (*dto.RefundDetail, error) {
	return d.response, d.err
}

func (d *refundDriver) Callback(context.Context, *http.Request) (*dto.CallbackRefundDetail, error) {
	return d.callback, d.err
}

func testApp() *model.Application {
	return &model.Application{MchNo: "merchant", AppNo: "app", ProxyHost: "proxy.invalid", ProxyPort: 8080}
}

func testAccount() *entity.PaymentAccount {
	return &entity.PaymentAccount{AccountNo: "acct", Channel: channel.Channel_Chengxinfu.String()}
}

func pendingOrder() *entity.PaymentOrder {
	return &entity.PaymentOrder{
		MchNo: "merchant", AppNo: "app", OrderNo: "order", TradeNo: "trade",
		PaymentAccountNo: "acct", PaymentAmount: 500, Currency: "CNY", Status: payment.Status_Pending,
	}
}
