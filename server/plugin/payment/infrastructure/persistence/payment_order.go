package persistence

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/go-sql-driver/mysql"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"time"

	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	"github.com/lihongsheng/pay-gateway/plugin/payment/enum"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

type paymentOrderRepoImpl struct {
	db  *gorm.DB
	rdb *redis.Client
}

func NewPaymentOrderRepo(db *gorm.DB, rdb *redis.Client) repo.PaymentOrderRepo {
	return &paymentOrderRepoImpl{db: db, rdb: rdb}
}

func (p *paymentOrderRepoImpl) DeletePaymentExpireRecordByIDs(ctx context.Context, ids []int64) error {
	return p.db.WithContext(ctx).Where("id in (?)", ids).Delete(&model.PaymentExpireRecord{}).Error
}

func (p *paymentOrderRepoImpl) DeletePaymentExpireRecordByID(ctx context.Context, id int64) error {
	return p.db.WithContext(ctx).Where("id = ?", id).Delete(&model.PaymentExpireRecord{}).Error
}

func (p *paymentOrderRepoImpl) SavePaymentExpireRecord(ctx context.Context, req *model.PaymentExpireRecord) error {
	return p.db.WithContext(ctx).Create(req).Error
}

// GetPaymentExpireRecord 按到期时间和主键继续扫描，同一秒内到期的订单也能逐批取完。
func (p *paymentOrderRepoImpl) GetPaymentExpireRecord(ctx context.Context, start, end time.Time, limit int, after time.Time, lastId int64) ([]*model.PaymentExpireRecord, error) {
	var m []*model.PaymentExpireRecord
	return m, p.db.WithContext(ctx).Where("expire_time >= ? and expire_time <= ? and (expire_time > ? OR (expire_time = ? AND id > ?))", start, end, after, after, lastId).Order("expire_time ASC, id ASC").Limit(limit).Find(&m).Error
}

func (p *paymentOrderRepoImpl) DeletePaymentExpireRecord(ctx context.Context, lastTime time.Time) error {
	return p.db.WithContext(ctx).Where("expire_time < ?", lastTime).Delete(&model.PaymentExpireRecord{}).Error
}

func (p *paymentOrderRepoImpl) ConfirmNotifyStatus(ctx context.Context, mch, app string, id int64, status enum.NotifyStatus) error {
	return p.db.WithContext(ctx).Model(&model.PaymentOrder{}).Where("mch_no=? AND app_no=? AND id = ?", mch, app, id).Update("notify_status", status).Error
}

func (p *paymentOrderRepoImpl) SearchModel(ctx context.Context, req *dto.SearchRequest) ([]*model.PaymentOrder, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}
	var m []*model.PaymentOrder
	query := p.buildQuery(ctx, req)
	page := 1
	pageSize := 10
	if req.Page > 0 {
		page = req.Page
	}
	if req.PageSize > 0 {
		pageSize = req.PageSize
	}
	// 游标与排序都使用创建时间和主键，时间相同的记录用主键确定下一页的边界。
	if req.UseCursor {
		if req.BeforeID > 0 {
			query = query.Where("created_at < ? OR (created_at = ? AND id < ?)", req.BeforeTime, req.BeforeTime, req.BeforeID)
		}
		query = query.Order("created_at DESC,id DESC")
	} else {
		query = query.Offset((page - 1) * pageSize).Order("id DESC")
	}
	err := query.Limit(pageSize).Find(&m).Error
	if err != nil {
		return nil, err
	}
	return m, nil
}

func (p *paymentOrderRepoImpl) GetModel(ctx context.Context, req public.QueryPaymentRequest, status []payment.Status) (*model.PaymentOrder, error) {
	var m *model.PaymentOrder
	if err := req.Validate(); err != nil {
		return nil, err
	}
	query := p.db.WithContext(ctx).Where("mch_no = ? and app_no = ?", req.MchNo, req.AppNo).Preload("PaymentOrderProducts", "mch_no = ? AND app_no = ?", req.MchNo, req.AppNo)
	if len(status) > 0 {
		query = query.Where("status in (?)", status)
	}
	if req.OrderNo != "" {
		query = query.Where("order_no = ?", req.OrderNo)
	}
	if req.TradeNo != "" {
		query = query.Where("trade_no = ?", req.TradeNo)
	}
	return m, query.First(&m).Error
}

func (p *paymentOrderRepoImpl) Search(ctx context.Context, req *dto.SearchRequest) ([]*entity.PaymentOrder, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}
	var m []*model.PaymentOrder
	query := p.buildQuery(ctx, req)
	page := 1
	pageSize := 10
	if req.Page > 0 {
		page = req.Page
	}
	if req.PageSize > 0 {
		pageSize = req.PageSize
	}
	err := query.Offset((page - 1) * pageSize).Limit(pageSize).Find(&m).Error
	if err != nil {
		return nil, err
	}
	var results = make([]*entity.PaymentOrder, 0, len(m))
	for _, item := range m {
		results = append(results, buildEntity(item))
	}
	return results, nil
}

func (p *paymentOrderRepoImpl) buildQuery(ctx context.Context, req *dto.SearchRequest) *gorm.DB {
	query := p.db.WithContext(ctx).Model(&model.PaymentOrder{}).Where("mch_no = ?", req.MchNo).
		Where("created_at >= ?", req.StartTime).Where("created_at <= ?", req.EndTime)
	if req.OrderNo != "" {
		query = query.Where("order_no = ?", req.OrderNo)
	}
	if req.AppNo != "" {
		query = query.Where("app_no = ?", req.AppNo)
	}
	if req.TradeNo != "" {
		query = query.Where("trade_no = ?", req.TradeNo)
	}
	if req.Status > 0 {
		query = query.Where("status = ?", req.Status)
	}
	return query
}
func (p *paymentOrderRepoImpl) Count(ctx context.Context, req *dto.SearchRequest) (int64, error) {
	if err := req.Validate(); err != nil {
		return 0, err
	}
	var m = int64(0)
	query := p.buildQuery(ctx, req)
	err := query.Count(&m).Error
	if err != nil {
		return 0, err
	}
	return m, nil
}

func (p *paymentOrderRepoImpl) UpdateStatus(ctx context.Context, req *entity.PaymentOrder, old payment.Status, updates map[string]interface{}) error {
	keys := p.getOrderKey(public.QueryPaymentRequest{
		MchNo:   req.MchNo,
		AppNo:   req.AppNo,
		OrderNo: req.OrderNo,
		TradeNo: req.TradeNo,
	})
	if p.rdb != nil {
		p.rdb.Del(ctx, keys...)
	}
	err := p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 把读取时的旧状态作为更新条件，回调和查单并发时，已变化的订单交由调用方重新读取。
		result := tx.Model(&model.PaymentOrder{}).Where("mch_no=? AND app_no=? AND id=? AND status=?", req.MchNo, req.AppNo, req.ID, old).Updates(updates)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrOrderChanged
		}
		// 只有状态真正切换才写事件，单独补齐渠道流水号不会重复触发统计和通知。
		if status, ok := updates["status"].(payment.Status); ok && status != old {
			copy := *req
			copy.Status = old
			copy.SetStatus(status)
			evt := copy.GetEvents()
			if details := req.GetEvents(); details != nil && details.NewStatus == status {
				evt.ErrCode = details.ErrCode
			}
			evt.Retry = req.Retry
			// 同一订单可多次进入临时失败，事件编号加入重试次数，以区分不同支付尝试。
			if status == payment.Status_TempFailed {
				evt.EventId = fmt.Sprintf("%s_%d", evt.EventId, req.Retry)
			}
			return enqueue(tx, req.MchNo, "payment", evt.EventId, evt)
		}
		return nil
	})
	// 事务结束后再次清理两种单号对应的缓存，减少并发查询回填旧值的影响。
	p.invalidate(ctx, req)
	return err
}

func (p *paymentOrderRepoImpl) genOrderKey(req public.QueryPaymentRequest) string {
	return fmt.Sprintf("order:%s:%s:%s:%s", req.MchNo, req.AppNo, req.OrderNo, req.TradeNo)
}

func (p *paymentOrderRepoImpl) getOrderKey(req public.QueryPaymentRequest) []string {
	return []string{
		fmt.Sprintf("order:%s:%s:%s:%s", req.MchNo, req.AppNo, req.OrderNo, req.TradeNo),
		fmt.Sprintf("order:%s:%s:%s:%s", req.MchNo, req.AppNo, "", req.TradeNo),
		fmt.Sprintf("order:%s:%s:%s:%s", req.MchNo, req.AppNo, req.OrderNo, ""),
	}
}

func (p *paymentOrderRepoImpl) GetOrderWithCache(ctx context.Context, req public.QueryPaymentRequest) (resultValue *entity.PaymentOrder, resultErr error) {
	defer func() { resultErr = normalize(resultErr) }()
	if err := req.Validate(); err != nil {
		return nil, err
	}
	var m model.PaymentOrder
	var order entity.PaymentOrder
	key := p.genOrderKey(req)
	cache, err := p.rdb.Get(ctx, key).Result()
	if err == nil && len(cache) > 0 {
		_ = json.Unmarshal([]byte(cache), &order)
		if order.ID > 0 {
			return &order, nil
		}
	}
	// 缓存中没有有效主键时回源。商户和应用始终参与过滤，两个单号同时提供时必须都匹配。
	query := p.db.WithContext(ctx).Where("mch_no = ? and app_no = ?", req.MchNo, req.AppNo)
	if req.OrderNo != "" {
		query = query.Where("order_no = ?", req.OrderNo)
	}
	if req.TradeNo != "" {
		query = query.Where("trade_no = ?", req.TradeNo)
	}
	err = query.Order("id DESC").First(&m).Error
	if err != nil {
		return nil, err
	}
	r := buildEntity(&m)
	bytes, _ := json.Marshal(r)
	if len(bytes) > 0 {
		_ = p.rdb.Set(ctx, key, string(bytes), time.Minute*10)
	}
	return r, nil
}

// Save 仅创建收银台订单，实际支付前还需要通过 Reserve 取得调用渠道的处理权。
func (p *paymentOrderRepoImpl) Save(ctx context.Context, order *entity.PaymentOrder) error {
	if order.ID != 0 {
		return ErrOrderChanged
	}
	return p.insert(ctx, order)
}
func (p *paymentOrderRepoImpl) insert(ctx context.Context, order *entity.PaymentOrder) error {
	if order.MchNo == "" || order.AppNo == "" || order.OrderNo == "" {
		return fmt.Errorf("empty order key")
	}
	m := buildModel(order)
	err := p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(m).Error; err != nil {
			return err
		}
		// 在写入订单的事务中使用新主键构造首条事件，事务成功后才回填调用方的实体。
		copy := *order
		copy.ID = m.ID
		copy.Status = 0
		copy.SetStatus(order.Status)
		evt := copy.GetEvents()
		return enqueue(tx, m.MchNo, "payment", evt.EventId, evt)
	})
	if err == nil {
		order.ID = m.ID
		p.invalidate(ctx, order)
	}
	return err
}

func (p *paymentOrderRepoImpl) invalidate(ctx context.Context, o *entity.PaymentOrder) {
	if p.rdb != nil {
		p.rdb.Del(context.WithoutCancel(ctx), p.getOrderKey(public.QueryPaymentRequest{MchNo: o.MchNo, AppNo: o.AppNo, OrderNo: o.OrderNo, TradeNo: o.TradeNo})...)
	}
}

// Reserve 通过唯一键竞争新订单的处理权。已有订单则用旧状态做条件更新，成功后才能调用渠道。
func (p *paymentOrderRepoImpl) Reserve(ctx context.Context, o *entity.PaymentOrder) error {
	if o.ID == 0 {
		o.Status = payment.Status_Pending
		err := p.insert(ctx, o)
		if IsOrderConflict(err) {
			return repo.ErrOrderChanged
		}
		return err
	}
	if o.Status != payment.Status_Created && o.Status != payment.Status_TempFailed {
		return ErrOrderChanged
	}
	err := p.UpdateStatus(ctx, o, o.Status, map[string]interface{}{
		"status": payment.Status_Pending, "payment_account_no": o.PaymentAccountNo, "payment_method": o.PaymentMethod.String(),
		"payment_product": o.PaymentProduct.String(), "user_openid": o.UserOpenid, "device": o.Device,
	})
	if err == nil {
		o.Status = payment.Status_Pending
	}
	return err
}

func buildEntity(req *model.PaymentOrder) *entity.PaymentOrder {
	result := &entity.PaymentOrder{
		ID:                   req.ID,
		PaymentAccountNo:     req.PaymentAccountNo,
		AppNo:                req.AppNo,
		MchNo:                req.MchNo,
		OrderSubject:         req.OrderSubject,
		PaymentMethod:        payment.Payment(payment.Payment_value[req.PaymentMethod]),
		PaymentProduct:       payment.PaymentProduct(payment.PaymentProduct_value[req.PaymentProduct]),
		OrderNo:              req.OrderNo,
		OutMchTradeNo:        req.OutMchTradeNo,
		TradeNo:              req.TradeNo,
		Country:              req.Country,
		Device:               req.Device,
		System:               req.System,
		OrderAmount:          req.OrderAmount,
		PaymentAmount:        req.PaymentAmount,
		UserPaymentAmount:    0,
		Currency:             req.Currency,
		Status:               payment.Status(req.Status),
		StatusFrom:           req.StatusFrom,
		TimeExpire:           req.TimeExpire,
		OrderCreate:          req.OrderCreate,
		ExtParam:             req.ExtParam,
		RedirectURL:          req.RedirectURL,
		NotifyURL:            req.NotifyURL,
		OrderDesc:            req.OrderDesc,
		ThirdCode:            req.ThirdCode,
		ThirdMsg:             req.ThirdMsg,
		CreatedAt:            req.CreatedAt,
		PaymentOrderProducts: make([]entity.Product, 0, len(req.PaymentOrderProducts)),
		UserOpenid:           req.UserOpenid,
		NotifyStatus:         req.NotifyStatus,
		Retry:                req.Retry,
	}
	if len(req.PaymentOrderProducts) > 0 {
		for _, item := range req.PaymentOrderProducts {
			result.PaymentOrderProducts = append(result.PaymentOrderProducts, entity.Product{
				TradeNo:     req.TradeNo,
				ProductName: item.ProductName,
				AppNo:       req.AppNo,
				MchNo:       req.MchNo,
				Quantity:    int64(item.Quantity),
				Price:       int64(item.Price),
				Sku:         item.Sku,
				ProductDesc: item.ProductDesc,
				URL:         "",
				OrderNo:     req.OrderNo,
				ID:          item.ID,
			})
		}
	}
	if result.NotifyURL != "" && result.NotifyStatus == 0 {
		result.NotifyStatus = int64(enum.NotifyStatus_Init)
	}
	return result
}

func buildModel(req *entity.PaymentOrder) *model.PaymentOrder {
	result := &model.PaymentOrder{
		ID:                   req.ID,
		PaymentAccountNo:     req.PaymentAccountNo,
		AppNo:                req.AppNo,
		MchNo:                req.MchNo,
		OrderSubject:         req.OrderSubject,
		PaymentMethod:        req.PaymentMethod.String(),
		PaymentProduct:       req.PaymentProduct.String(),
		OrderNo:              req.OrderNo,
		OutMchTradeNo:        req.OutMchTradeNo,
		TradeNo:              req.TradeNo,
		Country:              req.Country,
		Device:               req.Device,
		System:               req.System,
		OrderAmount:          req.OrderAmount,
		PaymentAmount:        req.PaymentAmount,
		UserPaymentAmount:    0,
		Currency:             req.Currency,
		Status:               int64(req.Status),
		StatusFrom:           req.StatusFrom,
		TimeExpire:           req.TimeExpire,
		OrderCreate:          req.OrderCreate,
		ExtParam:             req.ExtParam,
		RedirectURL:          req.RedirectURL,
		NotifyURL:            req.NotifyURL,
		OrderDesc:            req.OrderDesc,
		ThirdCode:            req.ThirdCode,
		ThirdMsg:             req.ThirdMsg,
		CreatedAt:            req.CreatedAt,
		PaymentOrderProducts: make([]*model.PaymentOrderProduct, 0, len(req.PaymentOrderProducts)),
		Retry:                req.Retry,
		UserOpenid:           req.UserOpenid,
	}
	if len(req.PaymentOrderProducts) > 0 {
		for _, item := range req.PaymentOrderProducts {
			result.PaymentOrderProducts = append(result.PaymentOrderProducts, &model.PaymentOrderProduct{
				TradeNo:     req.TradeNo,
				ProductName: item.ProductName,
				AppNo:       req.AppNo,
				MchNo:       req.MchNo,
				Quantity:    int64(item.Quantity),
				Price:       int64(item.Price),
				Sku:         item.Sku,
				ProductDesc: item.ProductDesc,
				URL:         item.URL,
				OrderNo:     req.OrderNo,
				ID:          item.ID,
			})
		}
	}
	return result
}

func (p *paymentOrderRepoImpl) DeletePaymentRequestLog(ctx context.Context, lastTime time.Time) error {
	return p.db.WithContext(ctx).Where("created_at < ?", lastTime).Delete(&model.PaymentRequestLog{}).Error
}

func IsOrderConflict(err error) bool {
	var dup *mysql.MySQLError
	return errors.Is(err, ErrOrderChanged) || errors.Is(err, gorm.ErrDuplicatedKey) || (errors.As(err, &dup) && dup.Number == 1062)
}
