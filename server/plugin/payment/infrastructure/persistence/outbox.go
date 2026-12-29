package persistence

import (
	"context"
	"encoding/json"
	"time"

	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/event"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/lihongsheng/pay-gateway/queue"
	"gorm.io/gorm"
)

// 事务消息的持久化类型，写入和投递使用同一组标识。
const (
	outboxKindPayment = "payment"
	outboxKindRefund  = "refund"
)

var ErrOrderChanged = repo.ErrOrderChanged

// enqueue 使用订单写入时的事务保存事件快照，事务回滚时不会留下待发送的事件。
func enqueue(tx *gorm.DB, mch, kind, id string, evt event.Event) error {
	body, err := json.Marshal(evt)
	if err != nil {
		return err
	}
	return tx.Create(&model.OrderOutbox{MchNo: mch, Kind: kind, EventID: id, Payload: body, AvailableAt: time.Now()}).Error
}

// Dispatch 在订单事务之外投递事件。租约过期后可能再次发送，消费者需要按事件编号去重。
func Dispatch(ctx context.Context, db *gorm.DB, publisher queue.Publisher, paymentTopic, refundTopic string) error {
	if publisher == nil {
		return nil
	}
	db = db.WithContext(ctx)
	var batch []model.OrderOutbox
	now := time.Now()
	if err := db.Where("available_at <= ?", now).Order("available_at,id").Limit(100).Find(&batch).Error; err != nil {
		return err
	}
	for _, row := range batch {
		// 扫描本身不加锁。只有成功推迟可投递时间的实例才获得这一分钟的发送权。
		claimed := db.Model(&model.OrderOutbox{}).Where("id=? AND available_at<=?", row.ID, now).Update("available_at", time.Now().Add(time.Minute))
		if claimed.Error != nil {
			return claimed.Error
		}
		if claimed.RowsAffected == 0 {
			continue
		}
		topic := paymentTopic
		if row.Kind == outboxKindRefund {
			topic = refundTopic
		}
		if err := publisher.Publish(ctx, topic, row.EventID, row.Payload, 0); err != nil {
			return err
		}
		// 发布成功后才删记录。若此时异常退出，下一次投递会携带相同的事件编号。
		if err := db.Delete(&row).Error; err != nil {
			return err
		}
	}
	return nil
}
