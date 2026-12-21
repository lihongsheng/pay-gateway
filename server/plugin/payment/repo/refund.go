package repo

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/event"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"gorm.io/gorm/clause"
	"time"

	"github.com/lihongsheng/pay-gateway/plugin/payment/dto"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	enum2 "github.com/lihongsheng/pay-gateway/plugin/payment/enum"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/lihongsheng/payment-sdk/enum/refund"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

type RefundRepo interface {
	Reserve(context.Context, *model.RefundOrder) (bool, error)
	GetRefunds(ctx context.Context, mchNO, appNo, orderNo string, status []refund.Status) ([]*model.RefundOrder, error)
	GetFromCache(ctx context.Context, request public.RefundQueryRequest) (*model.RefundOrder, error)
	Save(ctx context.Context, refundOrder *model.RefundOrder) error
	CountAmount(ctx context.Context, mchNO, appNo, orderNo string, status []refund.Status) (int64, error)
	Search(ctx context.Context, req *dto.RefundSearchRequest) ([]*model.RefundOrder, error)
	Count(ctx context.Context, req *dto.RefundSearchRequest) (int64, error)
	ConfirmNotifyStatus(ctx context.Context, mch, app string, id int64, status enum2.NotifyStatus) error
	GetRefund(ctx context.Context, mchNO string, appNO string, refundTradeNo string) (*model.RefundOrder, error)
	//SaveWithTransaction(ctx context.Context, refundOrder *model.RefundOrder, tx *gorm.DB) error
}

type refundRepoImpl struct {
	db  *gorm.DB
	rdb *redis.Client
}

func NewRefundRepo(db *gorm.DB, rdb *redis.Client) RefundRepo {
	return &refundRepoImpl{db: db, rdb: rdb}
}

func (r *refundRepoImpl) GetRefund(ctx context.Context, mchNO string, appNO string, refundTradeNo string) (*model.RefundOrder, error) {
	var refundOrder model.RefundOrder
	err := r.db.WithContext(ctx).Where("mch_no = ? AND app_no = ? AND refund_trade_no = ?", mchNO, appNO, refundTradeNo).First(&refundOrder).Error
	if err != nil {
		return nil, err
	}
	return &refundOrder, nil
}

func (r *refundRepoImpl) ConfirmNotifyStatus(ctx context.Context, mch, app string, id int64, status enum2.NotifyStatus) error {
	return r.db.WithContext(ctx).Model(&model.RefundOrder{}).Where("mch_no=? AND app_no=? AND id = ?", mch, app, id).Update("notify_status", status).Error
}

func (r *refundRepoImpl) Search(ctx context.Context, req *dto.RefundSearchRequest) ([]*model.RefundOrder, error) {
	query := r.buildAdminQuery(ctx, req)
	var refunds []*model.RefundOrder
	if req.PageSize > 0 && req.Page > 0 {
		query = query.Offset((req.Page - 1) * req.PageSize).Limit(req.PageSize)
	}
	err := query.Order("id DESC").Find(&refunds).Error
	if err != nil {
		return nil, err
	}
	return refunds, nil
}

func (r *refundRepoImpl) Count(ctx context.Context, req *dto.RefundSearchRequest) (int64, error) {
	query := r.buildAdminQuery(ctx, req)
	var count int64
	err := query.Count(&count).Error
	if err != nil {
		return 0, err
	}
	return count, nil
}

func (r *refundRepoImpl) buildAdminQuery(ctx context.Context, req *dto.RefundSearchRequest) *gorm.DB {
	query := r.db.WithContext(ctx).Model(&model.RefundOrder{})
	if req.MchNo != "" {
		query = query.Where("mch_no = ?", req.MchNo)
	}
	if req.AppNo != "" {
		query = query.Where("app_no = ?", req.AppNo)
	}
	if req.OrderNo != "" {
		query = query.Where("order_no = ?", req.OrderNo)
	}
	if req.TradeNo != "" {
		query = query.Where("refund_trade_no = ?", req.TradeNo)
	}
	if req.RefundNo != "" {
		query = query.Where("refund_no = ?", req.RefundNo)
	}
	if !req.StartTime.IsZero() {
		query = query.Where("created_at >= ?", req.StartTime)
	}
	if !req.EndTime.IsZero() {
		query = query.Where("created_at <= ?", req.EndTime)
	}
	if req.Status != 0 {
		query = query.Where("status = ?", int64(req.Status))
	}
	return query
}

func (r *refundRepoImpl) CountAmount(ctx context.Context, mchNO, appNo, orderNo string, status []refund.Status) (int64, error) {
	var amount int64
	query := r.db.WithContext(ctx).Model(&model.RefundOrder{}).Select("IFNULL(SUM(refund_amount), 0) AS total_refund_amount").Where("mch_no = ? AND app_no = ? AND order_no = ?", mchNO, appNo, orderNo)
	if len(status) > 0 {
		s := []int64{}
		for _, v := range status {
			s = append(s, int64(v))
		}
		query = query.Where("status IN ?", s)
	}
	err := query.First(&amount).Error
	if err != nil {
		return 0, err
	}
	return amount, nil
}

func (r *refundRepoImpl) GetRefunds(ctx context.Context, mchNO, appNo, orderNo string, status []refund.Status) ([]*model.RefundOrder, error) {
	var refunds []*model.RefundOrder
	query := r.db.WithContext(ctx).Where("mch_no = ? AND app_no = ? AND order_no = ?", mchNO, appNo, orderNo)
	if len(status) > 0 {
		s := []int64{}
		for _, v := range status {
			s = append(s, int64(v))
		}
		query = query.Where("status IN ?", s)
	}
	err := query.Find(&refunds).Error
	if err != nil {
		return nil, err
	}
	return refunds, nil
}

func (r *refundRepoImpl) GetFromCache(ctx context.Context, req public.RefundQueryRequest) (*model.RefundOrder, error) {
	key := r.genRefundKey(req)
	var m model.RefundOrder
	cache, err := r.rdb.Get(ctx, key).Result()
	if err == nil && len(cache) > 0 {
		_ = json.Unmarshal([]byte(cache), &m)
		if m.ID > 0 {
			return &m, nil
		}
	}

	query := r.db.WithContext(ctx).Where("mch_no = ? AND app_no = ?", req.MchNo, req.AppNo)
	if req.RefundNo != "" {
		query = query.Where("refund_no = ?", req.RefundNo)
	}
	if req.RefundTradeNo != "" {
		query = query.Where("refund_trade_no = ?", req.RefundTradeNo)
	}
	err = query.First(&m).Error
	if err != nil {
		return nil, err
	}
	bytes, _ := json.Marshal(m)
	if len(bytes) > 0 {
		_ = r.rdb.Set(ctx, key, string(bytes), time.Minute*10)
	}
	return &m, nil
}

func (r *refundRepoImpl) genRefundKey(req public.RefundQueryRequest) string {
	return fmt.Sprintf("refund:%s:%s:%s:%s", req.MchNo, req.AppNo, req.RefundNo, req.RefundTradeNo)
}

func (r *refundRepoImpl) getRefundKey(req public.RefundQueryRequest) []string {
	return []string{
		fmt.Sprintf("refund:%s:%s:%s:%s", req.MchNo, req.AppNo, req.RefundNo, req.RefundTradeNo),
		fmt.Sprintf("refund:%s:%s:%s:%s", req.MchNo, req.AppNo, "", req.RefundTradeNo),
		fmt.Sprintf("refund:%s:%s:%s:%s", req.MchNo, req.AppNo, req.RefundNo, ""),
	}
}

func (r *refundRepoImpl) Save(ctx context.Context, refundOrder *model.RefundOrder) error {
	cacheKeys := r.getRefundKey(public.RefundQueryRequest{
		MchNo:         refundOrder.MchNo,
		AppNo:         refundOrder.AppNo,
		RefundNo:      refundOrder.RefundNo,
		RefundTradeNo: refundOrder.RefundTradeNo,
	})
	if r.rdb != nil {
		defer r.rdb.Del(context.WithoutCancel(ctx), cacheKeys...)
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var old model.RefundOrder
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND mch_no=? AND app_no=?", refundOrder.ID, refundOrder.MchNo, refundOrder.AppNo).First(&old).Error; err != nil {
			return err
		}
		if old.Status == refundOrder.Status {
			return nil
		}
		if old.Status != int64(refund.Status_Created) && old.Status != int64(refund.Status_Pending) && old.Status != int64(refund.Status_Abnormal) {
			return ErrOrderChanged
		}
		if old.RefundAmount != refundOrder.RefundAmount {
			return fmt.Errorf("refund amount mismatch")
		}
		updates := map[string]any{"status": refundOrder.Status, "status_from": refundOrder.StatusFrom, "out_mch_trade_no": refundOrder.OutMchTradeNo, "third_msg": refundOrder.ThirdMsg}
		if !refundOrder.SuccessTime.IsZero() {
			updates["success_time"] = refundOrder.SuccessTime
		}
		previous := old.Status
		result := tx.Model(&old).Where("mch_no=? AND app_no=? AND status=?", old.MchNo, old.AppNo, old.Status).Updates(updates)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrOrderChanged
		}
		evt := event.GetRefundOrderStatusEvent(refundOrder, refund.Status(refundOrder.Status))
		evt.OldStatus = refund.Status(previous)
		return enqueue(tx, old.MchNo, "refund", evt.EventId, evt)
	})
}

// Serialize reservations on the original payment, never across channel I/O.
func (r *refundRepoImpl) Reserve(ctx context.Context, m *model.RefundOrder) (bool, error) {
	created := false
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var order model.PaymentOrder
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("mch_no=? AND app_no=? AND order_no=?", m.MchNo, m.AppNo, m.OrderNo).First(&order).Error; err != nil {
			return err
		}
		var existing model.RefundOrder
		err := tx.Where("mch_no=? AND app_no=? AND refund_no=?", m.MchNo, m.AppNo, m.RefundNo).First(&existing).Error
		if err == nil {
			if existing.OrderNo != m.OrderNo || existing.RefundAmount != m.RefundAmount || existing.Currency != m.Currency {
				return fmt.Errorf("refund key conflict")
			}
			*m = existing
			return nil
		}
		if err != gorm.ErrRecordNotFound {
			return err
		}
		if m.RefundNo == "" || m.RefundAmount <= 0 || order.Currency != m.Currency || order.TradeNo != m.TradeNo || (order.Status != int64(payment.Status_Success) && order.Status != int64(payment.Status_Refund)) {
			return fmt.Errorf("invalid refund reservation")
		}
		var reserved int64
		if err := tx.Model(&model.RefundOrder{}).Where("mch_no=? AND app_no=? AND order_no=? AND status NOT IN ?", m.MchNo, m.AppNo, m.OrderNo, []refund.Status{refund.Status_Failed, refund.Status_Closed, refund.Status_Cancel}).Select("COALESCE(SUM(refund_amount),0)").Scan(&reserved).Error; err != nil {
			return err
		}
		if m.RefundAmount > order.PaymentAmount-reserved {
			return ErrRefundLimit
		}
		if m.NotifyURL != "" {
			m.NotifyStatus = int64(enum2.NotifyStatus_Init)
		}
		if err := tx.Omit("SuccessTime").Create(m).Error; err != nil {
			return err
		}
		created = true
		return nil
	})
	return created && err == nil, err
}

var ErrRefundLimit = fmt.Errorf("insufficient refundable amount")
