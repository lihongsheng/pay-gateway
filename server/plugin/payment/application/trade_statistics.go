package application

import (
	"context"
	"errors"
	system2 "github.com/lihongsheng/pay-gateway/model/system"

	"time"

	dtoSys "github.com/lihongsheng/pay-gateway/dto/system"

	event2 "github.com/lihongsheng/pay-gateway/plugin/payment/domain/event"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	"github.com/lihongsheng/pay-gateway/plugin/payment/enum"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"github.com/lihongsheng/payment-sdk/enum/refund"
)

// TradeStatisticsService 从订单事件生成并查询交易看板指标。
type TradeStatisticsService interface {
	// HandlePaymentEvent 按消费组 tag 去重后累计支付笔数与金额。
	HandlePaymentEvent(ctx context.Context, event *event2.PaymentOrderStatusEvent, tag string) error
	// HandleRefundEvent 按消费组 tag 去重，将成功退款归入原支付日。
	HandleRefundEvent(ctx context.Context, event *event2.RefundOrderStatusEvent, tag string) error
	// CountGroup 按自然日汇总区间内的平台交易。
	CountGroup(ctx context.Context, start, end time.Time) ([]*dto.TradeStatistic, error)
	// CountGroupMch 按商户筛选并按应用和日期汇总交易。
	CountGroupMch(ctx context.Context, mchNo string, start, end time.Time) ([]*dto.TradeStatistic, error)
	// CountGroupMchApp 按商户与应用筛选每日交易汇总。
	CountGroupMchApp(ctx context.Context, mchNo string, appNo string, start, end time.Time) ([]*dto.TradeStatistic, error)
	// CountGroupMchAppAccount 将应用每日交易进一步拆分到收单账号。
	CountGroupMchAppAccount(ctx context.Context, mchNo string, appNo string, start, end time.Time) ([]*dto.TradeStatistic, error)
	// SearchDashboard 按查询条件读取统计明细并批量补充关联名称。
	SearchDashboard(ctx context.Context, req *dto.MchTradeStatisticRequest) ([]*dto.TradeStatistic, error)
	// Count 返回符合看板查询条件的统计行数。
	Count(ctx context.Context, req *dto.MchTradeStatisticRequest) (int64, error)
	// AllOrderStatistics 按消费组去重，累计平台首次下单量。
	AllOrderStatistics(ctx context.Context, event *event2.PaymentOrderStatusEvent, tag string) error
	// MchAllOrderStatistics 按消费组去重，累计订单所属商户的首次下单量。
	MchAllOrderStatistics(ctx context.Context, event *event2.PaymentOrderStatusEvent, tag string) error
	// GetAllRequestOrder 返回区间内的请求订单总数，商户号为空时读取平台汇总。
	GetAllRequestOrder(ctx context.Context, mchNo string, start, end time.Time) (int64, error)
}
type tradeStatisticsService struct {
	unit                repo.UnitOfWork
	mchRepo             repo.MerchantReader
	appRepo             repo.ApplicationRepo
	paymentAccountRepo  repo.PaymentAccountRepo
	paymentOrderRepo    repo.PaymentOrderRepo
	tradeStatisticsRepo repo.TradeStaticsRepo
	eventRecordRepo     repo.EventRecordRepo
	statisticsRepo      repo.Statistics
}

func NewTradeStatisticsService(unit repo.UnitOfWork,
	mchRepo repo.MerchantReader,
	appRepo repo.ApplicationRepo,
	paymentAccountRepo repo.PaymentAccountRepo,
	paymentOrderRepo repo.PaymentOrderRepo,
	tradeStatisticsRepo repo.TradeStaticsRepo,
	eventRecordRepo repo.EventRecordRepo,
	statisticsRepo repo.Statistics,
) TradeStatisticsService {
	return &tradeStatisticsService{unit: unit,
		mchRepo:             mchRepo,
		appRepo:             appRepo,
		paymentAccountRepo:  paymentAccountRepo,
		paymentOrderRepo:    paymentOrderRepo,
		tradeStatisticsRepo: tradeStatisticsRepo,
		eventRecordRepo:     eventRecordRepo,
		statisticsRepo:      statisticsRepo,
	}
}

func (t *tradeStatisticsService) GetAllRequestOrder(ctx context.Context, mchNo string, start, end time.Time) (int64, error) {
	mch := enum.StatisticsAll
	if mchNo != "" {
		mch = mchNo
	}
	totalRequest, err := t.statisticsRepo.CountGroupMch(ctx, mch, enum.StatisticsAll, enum.StatisticsTag, enum.StatisticsKey, start, end)
	if err != nil && !errors.Is(err, repo.ErrNotFound) {
		return 0, err
	}
	if totalRequest == nil {
		return 0, nil
	}
	return totalRequest.Statistic, nil
}

func (t *tradeStatisticsService) AllOrderStatistics(ctx context.Context, event *event2.PaymentOrderStatusEvent, tag string) error {
	if !(event.NewStatus == payment.Status_Created || event.NewStatus == payment.Status_TempFailed || event.NewStatus == payment.Status_Failed || event.NewStatus == payment.Status_Pending) {
		return nil
	}
	statics := t.buildAllOrderStatistic(event)
	if statics == nil {
		return nil
	}
	exits, _ := t.eventRecordRepo.Get(ctx, event.EventId, event.EventType, tag)
	if exits != nil {
		return nil
	}
	// 预查只能过滤已处理的事件，事务内再以唯一键保护计数，防止并发投递重复累加。
	err := t.unit.Within(ctx, func(ctx context.Context) error {
		er := &model.EventProcessRecord{
			EventID:     event.EventId,
			EventType:   event.EventType,
			ProcessedAt: time.Now().Unix(),
			CreatedAt:   time.Now(),
			Consumer:    tag,
		}
		// 唯一键防重复统计
		if err := t.eventRecordRepo.Save(ctx, er); err != nil {
			return err
		}
		return t.statisticsRepo.Save(ctx, statics)
	})
	return err
}

func (t *tradeStatisticsService) buildAllOrderStatistic(event *event2.PaymentOrderStatusEvent) *model.Statistic {
	statics := &model.Statistic{
		AppNo:         enum.StatisticsAll,
		StatisticDate: event.CreateAt,
		MchNo:         enum.StatisticsAll,
		StatisticKey:  enum.StatisticsKey,
		StatisticTag:  enum.StatisticsTag,
	}
	handler := false
	switch event.NewStatus {
	case payment.Status_Created, payment.Status_Pending, payment.Status_TempFailed, payment.Status_Failed:
		// 总单量只统计没有前态的首次事件，同一订单后续进入其他状态不再增加总单量。
		if event.OldStatus == 0 {
			statics.Statistic = 1
			handler = true
		}
	}
	if handler {
		return statics
	}
	return nil
}
func (t *tradeStatisticsService) MchAllOrderStatistics(ctx context.Context, event *event2.PaymentOrderStatusEvent, tag string) error {
	if !(event.NewStatus == payment.Status_Created || event.NewStatus == payment.Status_TempFailed || event.NewStatus == payment.Status_Failed || event.NewStatus == payment.Status_Pending) {
		return nil
	}
	statics := t.buildMchOrderStatistic(event)
	if statics == nil {
		return nil
	}
	exits, _ := t.eventRecordRepo.Get(ctx, event.EventId, event.EventType, tag)
	if exits != nil {
		return nil
	}
	err := t.unit.Within(ctx, func(ctx context.Context) error {
		er := &model.EventProcessRecord{
			EventID:     event.EventId,
			EventType:   event.EventType,
			ProcessedAt: time.Now().Unix(),
			CreatedAt:   time.Now(),
			Consumer:    tag,
		}
		// 唯一键防重复统计
		if err := t.eventRecordRepo.Save(ctx, er); err != nil {
			return err
		}
		return t.statisticsRepo.Save(ctx, statics)
	})
	return err
}

func (t *tradeStatisticsService) buildMchOrderStatistic(event *event2.PaymentOrderStatusEvent) *model.Statistic {
	statics := &model.Statistic{
		AppNo:         enum.StatisticsAll,
		StatisticDate: event.CreateAt,
		MchNo:         event.MchNo,
		StatisticKey:  enum.StatisticsKey,
		StatisticTag:  enum.StatisticsTag,
	}
	handler := false
	switch event.NewStatus {
	case payment.Status_Created, payment.Status_Pending, payment.Status_TempFailed, payment.Status_Failed:
		if event.OldStatus == 0 {
			statics.Statistic = 1
			handler = true
		}
	}
	if handler {
		return statics
	}
	return nil
}

func (t *tradeStatisticsService) Count(ctx context.Context, req *dto.MchTradeStatisticRequest) (int64, error) {
	if req.StartTime.IsZero() || req.EndTime.IsZero() {
		return 0, errors.New("start or end time can not be empty")
	}

	return t.tradeStatisticsRepo.Count(ctx, req)
}

func (t *tradeStatisticsService) SearchDashboard(ctx context.Context, req *dto.MchTradeStatisticRequest) ([]*dto.TradeStatistic, error) {
	if req.StartTime.IsZero() || req.EndTime.IsZero() {
		return nil, errors.New("start or end time can not be empty")
	}

	models, err := t.tradeStatisticsRepo.SearchDashboard(ctx, req)
	if err != nil {
		return nil, err
	}
	if len(models) == 0 {
		return []*dto.TradeStatistic{}, nil
	}
	return t.buildTradeStatistic(ctx, models)
}
func (t *tradeStatisticsService) CountGroup(ctx context.Context, start, end time.Time) ([]*dto.TradeStatistic, error) {
	if start.IsZero() || end.IsZero() {
		return nil, errors.New("start or end time can not be empty")
	}

	models, err := t.tradeStatisticsRepo.CountGroup(ctx, start, end)
	if err != nil {
		return nil, err
	}
	if len(models) == 0 {
		return []*dto.TradeStatistic{}, nil
	}

	return t.buildTradeStatistic(ctx, models)
}
func (t *tradeStatisticsService) CountGroupMch(ctx context.Context, mchNo string, start, end time.Time) ([]*dto.TradeStatistic, error) {
	if start.IsZero() || end.IsZero() {
		return nil, errors.New("start or end time can not be empty")
	}
	if mchNo == "" {
		return nil, errors.New("mchNo can not be empty")
	}
	models, err := t.tradeStatisticsRepo.CountGroupMch(ctx, mchNo, start, end)
	if err != nil {
		return nil, err
	}
	if len(models) == 0 {
		return []*dto.TradeStatistic{}, nil
	}
	return t.buildTradeStatistic(ctx, models)
}
func (t *tradeStatisticsService) CountGroupMchApp(ctx context.Context, mchNo string, appNo string, start, end time.Time) ([]*dto.TradeStatistic, error) {
	if start.IsZero() || end.IsZero() {
		return nil, errors.New("start or end time can not be empty")
	}
	if mchNo == "" {
		return nil, errors.New("mchNo can not be empty")
	}
	if appNo == "" {
		return nil, errors.New("appNo can not be empty")
	}
	models, err := t.tradeStatisticsRepo.CountGroupMchApp(ctx, mchNo, appNo, start, end)
	if err != nil {
		return nil, err
	}
	if len(models) == 0 {
		return []*dto.TradeStatistic{}, nil
	}
	return t.buildTradeStatistic(ctx, models)
}
func (t *tradeStatisticsService) CountGroupMchAppAccount(ctx context.Context, mchNo string, appNo string, start, end time.Time) ([]*dto.TradeStatistic, error) {
	models, err := t.tradeStatisticsRepo.CountGroupMchAppAccount(ctx, mchNo, appNo, start, end)
	if err != nil {
		return nil, err
	}
	if len(models) == 0 {
		return []*dto.TradeStatistic{}, nil
	}
	return t.buildTradeStatistic(ctx, models)
}

func (t *tradeStatisticsService) buildTradeStatistic(ctx context.Context, models []*model.TradeStatistic) ([]*dto.TradeStatistic, error) {
	var mchNos = []string{}
	var mchNosExists = map[string]struct{}{}
	var appNos = []string{}
	var accountNos = []string{}
	// 先收集并去重三类编号，再批量查名称，避免为每一行报表分别访问仓储。
	for _, v := range models {
		if v.MchNo != "" {
			if _, ok := mchNosExists[v.MchNo]; !ok {
				mchNos = append(mchNos, v.MchNo)
				mchNosExists[v.MchNo] = struct{}{}
			}
		}
		if v.AppNo != "" {
			if _, ok := mchNosExists[v.AppNo]; !ok {
				appNos = append(appNos, v.AppNo)
				mchNosExists[v.AppNo] = struct{}{}
			}
		}
		if v.AccountNo != "" {
			if _, ok := mchNosExists[v.AccountNo]; !ok {
				accountNos = append(accountNos, v.AccountNo)
				mchNosExists[v.AccountNo] = struct{}{}
			}
		}
	}
	var mchMap = map[string]*system2.Merchant{}
	var mchAppMap = map[string]*model.Application{}
	var paymentAccountMap = map[string]*model.PaymentAccount{}
	if len(mchNos) > 0 {
		mchInfos, err := t.mchRepo.Search(ctx, dtoSys.MchQueryRequest{MchNos: mchNos, Page: 1, PageSize: len(mchNos)})
		if err != nil {
			return nil, err
		}
		for _, v := range mchInfos {
			mchMap[v.MchNo] = v
		}
	}
	if len(appNos) > 0 {
		mchApps, err := t.appRepo.Search(ctx, &dto.ApplicationQueryRequest{AppNos: appNos, Page: 1, PageSize: len(appNos)})
		if err != nil {
			return nil, err
		}
		for _, v := range mchApps {
			mchAppMap[v.AppNo] = v
		}
	}
	if len(accountNos) > 0 {
		paymentAccounts, err := t.paymentAccountRepo.GetOnlyAccountNo(ctx, accountNos)
		if err != nil {
			return nil, err
		}
		for _, v := range paymentAccounts {
			paymentAccountMap[v.AccountNo] = v
		}
	}
	var tradeStatistics = make([]*dto.TradeStatistic, 0, len(models))
	for _, v := range models {
		mchName := ""
		if mchMap[v.MchNo] != nil {
			mchName = mchMap[v.MchNo].MchName
		}
		appName := ""
		if mchAppMap[v.AppNo] != nil {
			appName = mchAppMap[v.AppNo].AppName
		}
		accountName := ""
		if paymentAccountMap[v.AccountNo] != nil {
			accountName = paymentAccountMap[v.AccountNo].Name
		}
		tradeStatistics = append(tradeStatistics, &dto.TradeStatistic{
			AppName:       appName,
			MchName:       mchName,
			AccountName:   accountName,
			AppNo:         v.AppNo,
			AccountNo:     v.AccountNo,
			MchNo:         v.MchNo,
			StatisticDate: v.StatisticDate.Format("2006-01-02"),
			TotalOrder:    v.TotalOrder,
			SuccessOrder:  v.SuccessOrder,
			TotalAmount:   v.TotalAmount,
			SuccessAmount: v.SuccessAmount,
			RefundOrder:   v.RefundOrder,
			RefundAmount:  v.RefundAmount,
		})
	}
	return tradeStatistics, nil
}

func (t *tradeStatisticsService) HandlePaymentEvent(ctx context.Context, event *event2.PaymentOrderStatusEvent, tag string) error {
	if !(event.NewStatus == payment.Status_Success || event.NewStatus == payment.Status_Failed || event.NewStatus == payment.Status_Pending) {
		return nil
	}
	statics := t.buildPaymentTradeStatistic(event)
	if statics == nil {
		return nil
	}
	exits, _ := t.eventRecordRepo.Get(ctx, event.EventId, event.EventType, tag)
	if exits != nil {
		return nil
	}
	err := t.unit.Within(ctx, func(ctx context.Context) error {
		er := &model.EventProcessRecord{
			EventID:     event.EventId,
			EventType:   event.EventType,
			ProcessedAt: time.Now().Unix(),
			CreatedAt:   time.Now(),
			Consumer:    tag,
		}
		// 唯一键防重复统计
		if err := t.eventRecordRepo.Save(ctx, er); err != nil {
			return err
		}
		return t.tradeStatisticsRepo.Save(ctx, statics)
	})
	return err
}

func (t *tradeStatisticsService) buildPaymentTradeStatistic(event *event2.PaymentOrderStatusEvent) *model.TradeStatistic {
	statics := &model.TradeStatistic{
		AppNo:         event.AppNo,
		AccountNo:     event.AccountNo,
		StatisticDate: event.CreateAt,
		MchNo:         event.MchNo,
	}
	handler := false
	// 处理中累计请求笔数与金额，成功单独记成交指标，直接失败时根据前态补记请求。
	switch event.NewStatus {
	case payment.Status_Pending:
		statics.TotalOrder = 1
		statics.TotalAmount = event.Amount
		handler = true
	case payment.Status_Success:
		statics.SuccessOrder = 1
		statics.SuccessAmount = event.Amount
		handler = true
	case payment.Status_Failed:
		if event.OldStatus == payment.Status_Created || event.OldStatus == payment.Status_TempFailed {
			statics.TotalOrder = 1
			statics.TotalAmount = event.Amount
			handler = true
		}
	}
	if handler {
		return statics
	}
	return nil
}

func (t *tradeStatisticsService) HandleRefundEvent(ctx context.Context, event *event2.RefundOrderStatusEvent, tag string) error {
	if !(event.NewStatus == refund.Status_Success) {
		return nil
	}
	exits, _ := t.eventRecordRepo.Get(ctx, event.EventId, event.EventType, tag)
	if exits != nil {
		return nil
	}
	statics, err := t.buildRefundTradeStatistic(ctx, event)
	if err != nil {
		return err
	}
	err = t.unit.Within(ctx, func(ctx context.Context) error {
		er := &model.EventProcessRecord{
			EventID:     event.EventId,
			EventType:   event.EventType,
			ProcessedAt: time.Now().Unix(),
			CreatedAt:   time.Now(),
			Consumer:    tag,
		}
		// 唯一键防重复统计
		if err := t.eventRecordRepo.Save(ctx, er); err != nil {
			return err
		}
		return t.tradeStatisticsRepo.Save(ctx, statics)
	})
	return err
}

func (t *tradeStatisticsService) buildRefundTradeStatistic(ctx context.Context, event *event2.RefundOrderStatusEvent) (*model.TradeStatistic, error) {
	// 退款统计按原支付单的创建日归集，跨日退款也要先读回原单日期。
	payOrder, err := t.paymentOrderRepo.GetOrderWithCache(ctx, public.QueryPaymentRequest{
		OrderNo: event.OrderNo,
		AppNo:   event.AppNo,
		TradeNo: "",
		MchNo:   event.MchNo,
	})
	if err != nil {
		return nil, err
	}
	statics := &model.TradeStatistic{
		AppNo:         event.AppNo,
		AccountNo:     event.AccountNo,
		StatisticDate: payOrder.CreatedAt,
		MchNo:         event.MchNo,
	}
	switch event.NewStatus {
	case refund.Status_Success:
		statics.RefundOrder = 1
		statics.RefundAmount = event.Amount
	}
	return statics, nil
}
