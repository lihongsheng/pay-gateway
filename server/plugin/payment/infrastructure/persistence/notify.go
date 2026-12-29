package persistence

import (
	"context"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"time"

	"github.com/lihongsheng/pay-gateway/plugin/payment/enum"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"gorm.io/gorm"
)

type notifyRepoImpl struct {
	db *gorm.DB
}

func NewNotifyRepo(db *gorm.DB) repo.NotifyRepo {
	return &notifyRepoImpl{db: db}
}

func (n *notifyRepoImpl) CountRetry(ctx context.Context, start time.Time, end time.Time, notifyType enum.NotifyType) (int64, error) {
	var count int64
	err := n.db.WithContext(ctx).Model(&model.NotifyRecord{}).
		Where("last_notify_time BETWEEN ? AND ?", start, end).
		Where("notify_status = ?", int64(enum.NotifyStatus_Init)).
		Where("notify_type = ?", int64(notifyType)).
		Count(&count).Error
	return count, err
}

func (n *notifyRepoImpl) GetById(ctx context.Context, id int64) (*model.NotifyRecord, error) {
	var m model.NotifyRecord
	err := n.db.WithContext(ctx).Where("id = ?", id).First(&m).Error
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// GetRetry 使用时间和主键联合翻页，避免同一时间到期的多条通知跨批次漏扫。
func (n *notifyRepoImpl) GetRetry(ctx context.Context, start time.Time, end time.Time, after time.Time, lastId int64, limit int, notifyType enum.NotifyType) ([]*model.NotifyRecord, error) {
	var m []*model.NotifyRecord
	err := n.db.WithContext(ctx).
		Where("last_notify_time BETWEEN ? AND ?", start, end).
		Where("last_notify_time > ? OR (last_notify_time = ? AND id > ?)", after, after, lastId).
		Where("notify_status = ?", int64(enum.NotifyStatus_Init)).
		Where("notify_type = ?", int64(notifyType)).
		Order("last_notify_time ASC,id ASC").Limit(limit).Find(&m).Error
	if err != nil {
		return nil, err
	}
	return m, nil
}

func (n *notifyRepoImpl) Get(ctx context.Context, mchNO, appNo string, notifyType enum.NotifyType, outNo string) (resultValue *model.NotifyRecord, resultErr error) {
	defer func() { resultErr = normalize(resultErr) }()
	var m model.NotifyRecord
	err := n.db.WithContext(ctx).
		Where("mch_no = ? AND app_no = ? AND notify_type = ? AND out_no = ?", mchNO, appNo, int64(notifyType), outNo).
		First(&m).Error
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (n *notifyRepoImpl) Save(ctx context.Context, record *model.NotifyRecord) error {
	return n.db.WithContext(ctx).Create(record).Error
}

func (n *notifyRepoImpl) UpdateStatus(ctx context.Context, id int64, status enum.NotifyStatus, result string) error {
	return n.db.WithContext(ctx).Model(&model.NotifyRecord{}).Where("id = ?", id).Updates(map[string]interface{}{
		"notify_status": status,
		"res_result":    result,
	}).Error
}

// Retry 同步推进持久化轮次和下次通知时间，旧轮次的延迟消息将无法领取。
func (n *notifyRepoImpl) Retry(ctx context.Context, notifyID int64, nextTime time.Time) error {
	return n.db.WithContext(ctx).Model(&model.NotifyRecord{}).Where("id = ?", notifyID).Updates(map[string]interface{}{
		"notify_count":     gorm.Expr("notify_count + 1"),
		"last_notify_time": nextTime,
	}).Error
}

func (n *notifyRepoImpl) Delete(ctx context.Context, lastTime time.Time) error {
	return n.db.WithContext(ctx).Where("created_at <= ?", lastTime).Delete(&model.NotifyRecord{}).Error
}

// Claim 让延迟消息和定时补偿竞争同一轮到期通知的发送权。
func (n *notifyRepoImpl) Claim(ctx context.Context, id int64, kind enum.NotifyType, count int, mch, app, out string) (bool, error) {
	now := time.Now()
	// 通过一次条件更新将到期时间推迟一分钟。期间其他消费者不能重复领取，超时后可由补偿任务接手。
	tx := n.db.WithContext(ctx).Model(&model.NotifyRecord{}).
		Where("id = ? AND notify_status = ? AND notify_type = ? AND notify_count = ?", id, enum.NotifyStatus_Init, kind, count).
		Where("mch_no = ? AND app_no = ? AND out_no = ? AND last_notify_time <= ?", mch, app, out, now).
		Update("last_notify_time", now.Add(time.Minute))
	return tx.RowsAffected == 1, tx.Error
}
