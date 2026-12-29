package persistence

import (
	"context"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"time"

	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"gorm.io/gorm"
)

type eventRecordRepoImpl struct {
	db *gorm.DB
}

func NewEventRecordRepo(db *gorm.DB) repo.EventRecordRepo {
	return &eventRecordRepoImpl{db: db}
}

// Save 必须在业务事务内执行，避免统计写入失败后留下已消费标记。
func (e *eventRecordRepoImpl) Save(ctx context.Context, record *model.EventProcessRecord) error {
	tx, ok := ctx.Value(transactionKey{}).(*gorm.DB)
	if !ok {
		return errNoTransaction
	}
	return tx.WithContext(ctx).Create(record).Error
}

// Get 按消费者区分处理进度，同一订单事件可以分别驱动路由统计和交易统计。
func (e *eventRecordRepoImpl) Get(ctx context.Context, eventID string, eventType string, consumer string) (*model.EventProcessRecord, error) {
	var record *model.EventProcessRecord
	err := e.db.WithContext(ctx).Where("event_id = ? and event_type = ? and consumer = ?", eventID, eventType, consumer).First(&record).Error
	if err != nil {
		return nil, err
	}
	return record, nil
}

func (e *eventRecordRepoImpl) Delete(ctx context.Context, lastTime time.Time) error {
	return e.db.WithContext(ctx).Where("created_at < ?", lastTime).Delete(&model.EventProcessRecord{}).Error
}
