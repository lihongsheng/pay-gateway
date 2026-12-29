package repo

import (
	"context"
	"errors"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	"github.com/lihongsheng/pay-gateway/plugin/payment/enum"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"github.com/lihongsheng/payment-sdk/enum/refund"
	"time"
)

type ApplicationRepo interface {
	Get(ctx context.Context, appId int64) (*model.Application, error)
	Save(ctx context.Context, app *dto.ApplicationCreateRequest) (*model.Application, error)
	GetByAppNoFormCache(ctx context.Context, appNo string) (*model.Application, error)
	Search(ctx context.Context, req *dto.ApplicationQueryRequest) ([]*model.Application, error)
	Count(ctx context.Context, req *dto.ApplicationQueryRequest) (int64, error)
	ChangeStatus(ctx context.Context, appId int64, status enum.MchStatus) error
	GetAppByNoAndMchNoCache(ctx context.Context, appNo string, mchNo string) (*dto.ApplicationCacheInfo, error)
	DelAppCache(ctx context.Context, appNo string, mchNo string) error
	GetAllAppCacheKeys(ctx context.Context, mchNo string) ([]string, error)
	DelAllAppCacheKeys(ctx context.Context, mchNo string) error
	UpdateApplicationAccountVersion(ctx context.Context, appNo string, version string) error
	GetByAppNo(ctx context.Context, appNo string) (*model.Application, error)
}

type EventRecordRepo interface {
	Save(ctx context.Context, record *model.EventProcessRecord) error
	Get(ctx context.Context, eventID string, eventType string, consumer string) (*model.EventProcessRecord, error)
	Delete(ctx context.Context, lastTime time.Time) error
}

type NotifyRepo interface {
	// Claim 领取指定轮次的到期通知。返回 false 且无错误时，本次消费无需再发送。
	Claim(ctx context.Context, id int64, kind enum.NotifyType, count int, mch, app, out string) (bool, error)
	Get(ctx context.Context, mchNO, appNo string, notifyType enum.NotifyType, outNo string) (*model.NotifyRecord, error)
	Save(ctx context.Context, record *model.NotifyRecord) error
	Retry(ctx context.Context, notifyID int64, nextTime time.Time) error
	Delete(ctx context.Context, lastTime time.Time) error
	UpdateStatus(ctx context.Context, id int64, status enum.NotifyStatus, result string) error
	GetRetry(ctx context.Context, start time.Time, end time.Time, after time.Time, lastId int64, limit int, notifyType enum.NotifyType) ([]*model.NotifyRecord, error)
	GetById(ctx context.Context, id int64) (*model.NotifyRecord, error)
	CountRetry(ctx context.Context, start time.Time, end time.Time, notifyType enum.NotifyType) (int64, error)
}

type PaymentAccountRepo interface {
	GetFormCache(ctx context.Context, id int64) (*entity.PaymentAccount, error)
	GetByAccountNoFormCache(ctx context.Context, accNo string) (*entity.PaymentAccount, error)
	Save(ctx context.Context, app *dto.PaymentAccountCreateRequest) error
	GetByAppNo(ctx context.Context, appNo string, status []enum.MchStatus) ([]*entity.PaymentAccount, error)
	GetOnlyAppNO(ctx context.Context, appNo []string) ([]*model.PaymentAccount, error)
	GetOnlyAccountNo(ctx context.Context, accNo []string) ([]*model.PaymentAccount, error)
	SetPayValidateSuccess(ctx context.Context, accNo string) error
	GetByAppNoFormCache(ctx context.Context, appNo string, appAccountVersion string) ([]*entity.PaymentAccount, error)
	RefreshAppAccountsCache(ctx context.Context, appNo string, appAccountVersion string) error
}

type PaymentOrderRepo interface {
	GetOrderWithCache(ctx context.Context, req public.QueryPaymentRequest) (*entity.PaymentOrder, error)
	Save(ctx context.Context, order *entity.PaymentOrder) error
	// Reserve 成功后才允许请求支付渠道。遇到 ErrOrderChanged 应查回最新状态。
	Reserve(ctx context.Context, order *entity.PaymentOrder) error
	UpdateStatus(ctx context.Context, req *entity.PaymentOrder, old payment.Status, updates map[string]interface{}) error
	Search(ctx context.Context, req *dto.SearchRequest) ([]*entity.PaymentOrder, error)
	Count(ctx context.Context, req *dto.SearchRequest) (int64, error)
	GetModel(ctx context.Context, req public.QueryPaymentRequest, status []payment.Status) (*model.PaymentOrder, error)
	SearchModel(ctx context.Context, req *dto.SearchRequest) ([]*model.PaymentOrder, error)
	DeletePaymentRequestLog(ctx context.Context, lastTime time.Time) error
	ConfirmNotifyStatus(ctx context.Context, mch, app string, id int64, status enum.NotifyStatus) error
	SavePaymentExpireRecord(ctx context.Context, req *model.PaymentExpireRecord) error
	DeletePaymentExpireRecord(ctx context.Context, lastTime time.Time) error
	GetPaymentExpireRecord(ctx context.Context, start, end time.Time, limit int, after time.Time, lastId int64) ([]*model.PaymentExpireRecord, error)
	DeletePaymentExpireRecordByID(ctx context.Context, id int64) error
	DeletePaymentExpireRecordByIDs(ctx context.Context, ids []int64) error
}

type RefundRepo interface {
	// Reserve 返回是否首次占额。重放相同请求时回填原退款记录并返回 false。
	Reserve(context.Context, *model.RefundOrder) (bool, error)
	GetRefunds(ctx context.Context, mchNO, appNo, orderNo string, status []refund.Status) ([]*model.RefundOrder, error)
	GetFromCache(ctx context.Context, request public.RefundQueryRequest) (*model.RefundOrder, error)
	Save(ctx context.Context, refundOrder *model.RefundOrder) error
	CountAmount(ctx context.Context, mchNO, appNo, orderNo string, status []refund.Status) (int64, error)
	Search(ctx context.Context, req *dto.RefundSearchRequest) ([]*model.RefundOrder, error)
	Count(ctx context.Context, req *dto.RefundSearchRequest) (int64, error)
	ConfirmNotifyStatus(ctx context.Context, mch, app string, id int64, status enum.NotifyStatus) error
	GetRefund(ctx context.Context, mchNO string, appNO string, refundTradeNo string) (*model.RefundOrder, error)
}

type RouterRepo interface {
	// SaveEvent 将路由统计增量和事件处理标记放入同一事务，重复消息不再累计。
	SaveEvent(context.Context, *model.RouterAccountStatistic, string, string) error
	GetAppRouterStatisticFromCache(ctx context.Context, appNo string, t time.Time) ([]*model.RouterAccountStatistic, error)
	Save(ctx context.Context, statics *model.RouterAccountStatistic) error
	DeleteByDate(ctx context.Context, t time.Time) error
	UpdateCache(ctx context.Context, appNo string, t time.Time) error
}

type Statistics interface {
	Save(ctx context.Context, statics *model.Statistic) error
	Get(ctx context.Context, mchNo, appNo, statisticTag, statisticKey string, t time.Time) (*model.Statistic, error)
	CountGroupMch(ctx context.Context, mchNo, appNo, statisticTag, statisticKey string, start, end time.Time) (*model.Statistic, error)
}

type TradeStaticsRepo interface {
	Save(ctx context.Context, statics *model.TradeStatistic) error
	Get(ctx context.Context, mchNo string, appNo string, start, end time.Time) ([]*model.TradeStatistic, error)
	CountGroup(ctx context.Context, start, end time.Time) ([]*model.TradeStatistic, error)
	CountGroupMch(ctx context.Context, mchNo string, start, end time.Time) ([]*model.TradeStatistic, error)
	CountGroupMchApp(ctx context.Context, mchNo string, appNo string, start, end time.Time) ([]*model.TradeStatistic, error)
	CountGroupMchAppAccount(ctx context.Context, mchNo string, appNo string, start, end time.Time) ([]*model.TradeStatistic, error)
	SearchDashboard(ctx context.Context, req *dto.MchTradeStatisticRequest) ([]*model.TradeStatistic, error)
	Count(ctx context.Context, req *dto.MchTradeStatisticRequest) (int64, error)
}

var ErrNotFound = errors.New("payment: not found")
var ErrOrderChanged = errors.New("order state changed; reload before retrying")
var ErrRefundLimit = errors.New("insufficient refundable amount")

type UnitOfWork interface {
	// Within 将事务放入回调上下文，参与同一事务的仓储操作必须使用该上下文。
	Within(context.Context, func(context.Context) error) error
}
type Locker interface {
	// Acquire 区分锁被占用与底层故障，只有成功获得锁才可调用 release。
	Acquire(context.Context, string, time.Duration) (release func(), ok bool, err error)
}
