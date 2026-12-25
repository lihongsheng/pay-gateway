package model

import "time"

type Case struct {
	PreviousID  uint   `gorm:"not null;uniqueIndex:uk_risk_order"`
	ID          uint   `gorm:"primaryKey"`
	Merchant    string `gorm:"size:100;not null;uniqueIndex:uk_risk_order"`
	App         string `gorm:"size:100;not null;uniqueIndex:uk_risk_order"`
	OrderNo     string `gorm:"size:64;not null;uniqueIndex:uk_risk_order"`
	AmountMinor int64
	Currency    string `gorm:"size:12"`
	Country     string `gorm:"size:2"`
	Device      string `gorm:"size:20"`
	Status      string `gorm:"size:16;index"`
	Reason      string `gorm:"size:64"`
	Decision    string `gorm:"type:longtext"`
	CreatedAt   time.Time
	Reviewer    uint
	ReviewedAt  *time.Time
}

func (Case) TableName() string { return "risk_cases" }
