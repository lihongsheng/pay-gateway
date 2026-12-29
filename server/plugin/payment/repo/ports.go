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

// ApplicationRepo 管理应用配置、缓存及账号版本。
type ApplicationRepo interface {
	// Get 按应用主键读取数据库记录。
	Get(ctx context.Context, appId int64) (*model.Application, error)
	// Save 按请求主键决定新建或更新，返回保存后的应用。
	Save(ctx context.Context, app *dto.ApplicationCreateRequest) (*model.Application, error)
	// GetByAppNoFormCache 按应用编号先查缓存，未命中时回源数据库。
	GetByAppNoFormCache(ctx context.Context, appNo string) (*model.Application, error)
	// Search 按商户和应用条件分页检索应用。
	Search(ctx context.Context, req *dto.ApplicationQueryRequest) ([]*model.Application, error)
	// Count 统计筛选范围内的应用数，不受分页限制。
	Count(ctx context.Context, req *dto.ApplicationQueryRequest) (int64, error)
	// ChangeStatus 按应用主键写入新的启停状态。
	ChangeStatus(ctx context.Context, appId int64, status enum.MchStatus) error
	// GetAppByNoAndMchNoCache 按应用和商户编号获取包含商户信息的应用配置。
	GetAppByNoAndMchNoCache(ctx context.Context, appNo string, mchNo string) (*dto.ApplicationCacheInfo, error)
	// DelAppCache 清理指定应用及商户对应的缓存。
	DelAppCache(ctx context.Context, appNo string, mchNo string) error
	// GetAllAppCacheKeys 列出指定商户下各应用的缓存键。
	GetAllAppCacheKeys(ctx context.Context, mchNo string) ([]string, error)
	// DelAllAppCacheKeys 批量清理指定商户下的应用缓存。
	DelAllAppCacheKeys(ctx context.Context, mchNo string) error
	// UpdateApplicationAccountVersion 在账号写入事务中更新应用版本，通知各实例刷新账号列表。
	UpdateApplicationAccountVersion(ctx context.Context, appNo string, version string) error
	// GetByAppNo 通过应用编号直接查询数据库。
	GetByAppNo(ctx context.Context, appNo string) (*model.Application, error)
}

// EventRecordRepo 按消费组记录事件处理进度。
type EventRecordRepo interface {
	// Save 在业务事务内插入消费标记，唯一键冲突表示重复处理。
	Save(ctx context.Context, record *model.EventProcessRecord) error
	// Get 按事件编号、类型和消费组查询处理记录。
	Get(ctx context.Context, eventID string, eventType string, consumer string) (*model.EventProcessRecord, error)
	// Delete 清理截止时间之前的消费记录。
	Delete(ctx context.Context, lastTime time.Time) error
}

// NotifyRepo 管理商户通知、重试调度和任务领取。
type NotifyRepo interface {
	// Claim 按归属、类型和轮次领取到期通知，未领取到且无错误时跳过发送。
	Claim(ctx context.Context, id int64, kind enum.NotifyType, count int, mch, app, out string) (bool, error)
	// Get 按归属、通知类型和商户单号查询已有通知。
	Get(ctx context.Context, mchNO, appNo string, notifyType enum.NotifyType, outNo string) (*model.NotifyRecord, error)
	// Save 保存首次发送前的通知记录并回填主键。
	Save(ctx context.Context, record *model.NotifyRecord) error
	// Retry 推进重试轮次并设置下次允许发送的时间。
	Retry(ctx context.Context, notifyID int64, nextTime time.Time) error
	// Delete 按创建时间清理过期通知记录。
	Delete(ctx context.Context, lastTime time.Time) error
	// UpdateStatus 写入通知结果状态及商户应答摘要。
	UpdateStatus(ctx context.Context, id int64, status enum.NotifyStatus, result string) error
	// GetRetry 按通知类型和时间窗口扫描待重试记录，用时间和主键联合续页。
	GetRetry(ctx context.Context, start time.Time, end time.Time, after time.Time, lastId int64, limit int, notifyType enum.NotifyType) ([]*model.NotifyRecord, error)
	// GetById 按通知记录主键查询发送进度。
	GetById(ctx context.Context, id int64) (*model.NotifyRecord, error)
	// CountRetry 统计指定时间窗口内该类型的待重试记录数。
	CountRetry(ctx context.Context, start time.Time, end time.Time, notifyType enum.NotifyType) (int64, error)
}

// PaymentAccountRepo 维护收单账号及其支付产品和缓存。
type PaymentAccountRepo interface {
	// GetFormCache 按账号主键优先从缓存读取账号配置。
	GetFormCache(ctx context.Context, id int64) (*entity.PaymentAccount, error)
	// GetByAccountNoFormCache 按收单账号编号查缓存，未命中时回源。
	GetByAccountNoFormCache(ctx context.Context, accNo string) (*entity.PaymentAccount, error)
	// Save 在调用方事务内保存账号并同步增删支付方式。
	Save(ctx context.Context, app *dto.PaymentAccountCreateRequest) error
	// GetByAppNo 列出应用下的账号，状态列表为空时不按状态筛选。
	GetByAppNo(ctx context.Context, appNo string, status []enum.MchStatus) ([]*entity.PaymentAccount, error)
	// GetOnlyAppNO 按应用编号集合批量查询收单账号。
	GetOnlyAppNO(ctx context.Context, appNo []string) ([]*model.PaymentAccount, error)
	// GetOnlyAccountNo 按收单账号编号集合批量查询账号资料。
	GetOnlyAccountNo(ctx context.Context, accNo []string) ([]*model.PaymentAccount, error)
	// SetPayValidateSuccess 将通过测试支付的账号标记为已验证。
	SetPayValidateSuccess(ctx context.Context, accNo string) error
	// GetByAppNoFormCache 按账号版本读取应用的本地账号列表，刷新失败时直接查库。
	GetByAppNoFormCache(ctx context.Context, appNo string, appAccountVersion string) ([]*entity.PaymentAccount, error)
	// RefreshAppAccountsCache 按应用合并并发刷新请求，重新加载账号并记录版本。
	RefreshAppAccountsCache(ctx context.Context, appNo string, appAccountVersion string) error
}

// PaymentOrderRepo 负责支付单的占单、状态流转和过期检查。
type PaymentOrderRepo interface {
	// GetOrderWithCache 按商户、应用和订单标识查询支付实体，缓存未命中时读库。
	GetOrderWithCache(ctx context.Context, req public.QueryPaymentRequest) (*entity.PaymentOrder, error)
	// Save 创建支付单及初始状态事件，成功后回填主键，唯一键冲突返回 ErrOrderChanged。
	Save(ctx context.Context, order *entity.PaymentOrder) error
	// Reserve 仅为已落库的初始或临时失败订单取得调用渠道的处理权，返回 ErrOrderChanged 时应重新查单。
	Reserve(ctx context.Context, order *entity.PaymentOrder) error
	// UpdateStatus 仅在旧状态匹配时更新指定字段，状态变化时在同一事务内写入事件。
	UpdateStatus(ctx context.Context, req *entity.PaymentOrder, old payment.Status, updates map[string]interface{}) error
	// Search 按商户与时间区间分页返回支付实体。
	Search(ctx context.Context, req *dto.SearchRequest) ([]*entity.PaymentOrder, error)
	// Count 返回筛选条件匹配的支付单总数。
	Count(ctx context.Context, req *dto.SearchRequest) (int64, error)
	// GetModel 按订单标识直接查询数据库，可附加允许的状态列表。
	GetModel(ctx context.Context, req public.QueryPaymentRequest, status []payment.Status) (*model.PaymentOrder, error)
	// SearchModel 返回后台列表所需的订单记录，支持页码或时间与主键联合游标。
	SearchModel(ctx context.Context, req *dto.SearchRequest) ([]*model.PaymentOrder, error)
	// DeletePaymentRequestLog 清理截止时间之前的支付请求日志。
	DeletePaymentRequestLog(ctx context.Context, lastTime time.Time) error
	// ConfirmNotifyStatus 在商户和应用范围内按订单主键记录商户通知结果。
	ConfirmNotifyStatus(ctx context.Context, mch, app string, id int64, status enum.NotifyStatus) error
	// SavePaymentExpireRecord 登记待检查的订单和到期时间。
	SavePaymentExpireRecord(ctx context.Context, req *model.PaymentExpireRecord) error
	// DeletePaymentExpireRecord 批量清理截止时间之前的到期检查记录。
	DeletePaymentExpireRecord(ctx context.Context, lastTime time.Time) error
	// GetPaymentExpireRecord 按到期时间和主键续扫时间窗口，最多返回 limit 条记录。
	GetPaymentExpireRecord(ctx context.Context, start, end time.Time, limit int, after time.Time, lastId int64) ([]*model.PaymentExpireRecord, error)
	// DeletePaymentExpireRecordByID 按检查记录主键删除单条任务。
	DeletePaymentExpireRecordByID(ctx context.Context, id int64) error
	// DeletePaymentExpireRecordByIDs 按检查记录主键批量移除已处理任务。
	DeletePaymentExpireRecordByIDs(ctx context.Context, ids []int64) error
}

// RefundRepo 按原支付单控制可退额度并维护退款状态。
type RefundRepo interface {
	// Reserve 按原支付单占额，首次创建返回真，幂等重放返回假并回填已有退款记录。
	Reserve(context.Context, *model.RefundOrder) (bool, error)
	// GetRefunds 按原订单和可选退款状态获取退款列表。
	GetRefunds(ctx context.Context, mchNO, appNo, orderNo string, status []refund.Status) ([]*model.RefundOrder, error)
	// GetFromCache 按商户退款号或网关退款交易号优先从缓存查询。
	GetFromCache(ctx context.Context, request public.RefundQueryRequest) (*model.RefundOrder, error)
	// Save 锁定退款记录并提交状态变化及对应事件，重复状态不重复发布。
	Save(ctx context.Context, refundOrder *model.RefundOrder) error
	// CountAmount 按指定退款状态累计原订单的退款金额，单位为最小货币单位。
	CountAmount(ctx context.Context, mchNO, appNo, orderNo string, status []refund.Status) (int64, error)
	// Search 分页读取满足后台筛选条件的退款明细。
	Search(ctx context.Context, req *dto.RefundSearchRequest) ([]*model.RefundOrder, error)
	// Count 统计筛选范围内的退款记录总数。
	Count(ctx context.Context, req *dto.RefundSearchRequest) (int64, error)
	// ConfirmNotifyStatus 在商户和应用范围内按退款主键记录通知结果。
	ConfirmNotifyStatus(ctx context.Context, mch, app string, id int64, status enum.NotifyStatus) error
	// GetRefund 按商户、应用和网关退款交易号定位原退款记录。
	GetRefund(ctx context.Context, mchNO string, appNO string, refundTradeNo string) (*model.RefundOrder, error)
}

// RouterRepo 保存账号每日路由指标和限制信息。
type RouterRepo interface {
	// SaveEvent 按事件编号和类型去重，在同一事务中记录消费标记并累加账号统计。
	SaveEvent(context.Context, *model.RouterAccountStatistic, string, string) error
	// GetAppRouterStatisticFromCache 按应用和自然日获取各账号的统计及受限情况，缓存未命中时查库。
	GetAppRouterStatisticFromCache(ctx context.Context, appNo string, t time.Time) ([]*model.RouterAccountStatistic, error)
	// Save 按应用、账号和统计日累加请求指标并更新限制标识。
	Save(ctx context.Context, statics *model.RouterAccountStatistic) error
	// DeleteByDate 删除早于指定自然日的账号统计。
	DeleteByDate(ctx context.Context, t time.Time) error
	// UpdateCache 从数据库重新加载指定应用当日的路由统计并更新缓存。
	UpdateCache(ctx context.Context, appNo string, t time.Time) error
}

// Statistics 按业务指标键读写订单汇总值。
type Statistics interface {
	// Save 在事务内按商户、应用、日期和指标累加统计值。
	Save(ctx context.Context, statics *model.Statistic) error
	// Get 按商户、应用、指标分类和键查询单日数值。
	Get(ctx context.Context, mchNo, appNo, statisticTag, statisticKey string, t time.Time) (*model.Statistic, error)
	// CountGroupMch 汇总指定商户和应用在日期区间内的某一项指标。
	CountGroupMch(ctx context.Context, mchNo, appNo, statisticTag, statisticKey string, start, end time.Time) (*model.Statistic, error)
}

// TradeStaticsRepo 按统计日和收单账号聚合交易数据。
type TradeStaticsRepo interface {
	// Save 在业务事务中按商户、应用、账号和统计日累加交易指标。
	Save(ctx context.Context, statics *model.TradeStatistic) error
	// Get 读取指定商户和应用在起止日期内的统计记录。
	Get(ctx context.Context, mchNo string, appNo string, start, end time.Time) ([]*model.TradeStatistic, error)
	// CountGroup 按日期汇总平台交易指标。
	CountGroup(ctx context.Context, start, end time.Time) ([]*model.TradeStatistic, error)
	// CountGroupMch 按商户筛选，按应用和统计日分组汇总。
	CountGroupMch(ctx context.Context, mchNo string, start, end time.Time) ([]*model.TradeStatistic, error)
	// CountGroupMchApp 按商户和应用筛选后汇总每日交易。
	CountGroupMchApp(ctx context.Context, mchNo string, appNo string, start, end time.Time) ([]*model.TradeStatistic, error)
	// CountGroupMchAppAccount 按商户、应用、收单账号和统计日分组汇总。
	CountGroupMchAppAccount(ctx context.Context, mchNo string, appNo string, start, end time.Time) ([]*model.TradeStatistic, error)
	// SearchDashboard 按看板筛选条件读取统计行，日期倒序排列。
	SearchDashboard(ctx context.Context, req *dto.MchTradeStatisticRequest) ([]*model.TradeStatistic, error)
	// Count 统计看板查询匹配的记录行数。
	Count(ctx context.Context, req *dto.MchTradeStatisticRequest) (int64, error)
}

var ErrNotFound = errors.New("payment: not found")
var ErrOrderChanged = errors.New("order state changed; reload before retrying")
var ErrRefundLimit = errors.New("insufficient refundable amount")

// UnitOfWork 为需要一起提交的仓储操作提供事务边界。
type UnitOfWork interface {
	// Within 在事务上下文中执行回调，嵌套调用复用现有事务，回调返回错误时由外层回滚。
	Within(context.Context, func(context.Context) error) error
}

// Locker 为跨实例任务提供带期限的互斥锁。
type Locker interface {
	// Acquire 按键和有效期申请锁，ok 为假且无错误表示锁被占用，仅成功时调用 release 释放。
	Acquire(context.Context, string, time.Duration) (release func(), ok bool, err error)
}
