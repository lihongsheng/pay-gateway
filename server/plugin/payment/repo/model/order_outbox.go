package model

import "time"

// OrderOutbox 保存随订单事务提交的待投递事件，AvailableAt 同时表示下一次可领取时间。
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
