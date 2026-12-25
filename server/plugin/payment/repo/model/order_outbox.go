package model

import "time"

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
