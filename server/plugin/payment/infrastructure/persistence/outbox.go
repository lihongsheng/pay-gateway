package persistence

import (
	"context"
	"encoding/json"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"

	"time"

	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/event"
	"github.com/lihongsheng/pay-gateway/queue"
	"gorm.io/gorm"
)

var ErrOrderChanged = repo.ErrOrderChanged

type OrderOutbox struct {
	ID          int64     `gorm:"primaryKey"`
	MchNo       string    `gorm:"size:100;not null"`
	EventID     string    `gorm:"size:200;not null"`
	Kind        string    `gorm:"size:16;not null"`
	Payload     []byte    `gorm:"not null"`
	AvailableAt time.Time `gorm:"index:ix_order_event_due;not null"`
	CreatedAt   time.Time
}

func (OrderOutbox) TableName() string { return "payment_order_outbox" }

func enqueue(tx *gorm.DB, mch, kind, id string, evt event.Event) error {
	body, err := json.Marshal(evt)
	if err != nil {
		return err
	}
	return tx.Create(&OrderOutbox{MchNo: mch, Kind: kind, EventID: id, Payload: body, AvailableAt: time.Now()}).Error
}

// Dispatch confirms delivery outside the order transaction. A crashed worker's
// lease expires; consumers must deduplicate the stable event ID on replay.
func Dispatch(ctx context.Context, db *gorm.DB, publisher queue.Publisher, paymentTopic, refundTopic string) error {
	if publisher == nil {
		return nil
	}
	db = db.WithContext(ctx)
	var batch []OrderOutbox
	now := time.Now()
	if err := db.Where("available_at <= ?", now).Order("available_at,id").Limit(100).Find(&batch).Error; err != nil {
		return err
	}
	for _, row := range batch {
		claimed := db.Model(&OrderOutbox{}).Where("id=? AND available_at<=?", row.ID, now).Update("available_at", time.Now().Add(time.Minute))
		if claimed.Error != nil {
			return claimed.Error
		}
		if claimed.RowsAffected == 0 {
			continue
		}
		topic := paymentTopic
		if row.Kind == "refund" {
			topic = refundTopic
		}
		if err := publisher.Publish(ctx, topic, row.EventID, row.Payload, 0); err != nil {
			return err
		}
		if err := db.Delete(&row).Error; err != nil {
			return err
		}
	}
	return nil
}
