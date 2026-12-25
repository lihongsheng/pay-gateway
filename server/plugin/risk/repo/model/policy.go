package model

type Policy struct {
	ID         uint   `gorm:"primaryKey"`
	Merchant   string `gorm:"size:100;not null;index:idx_risk_active"`
	App        string `gorm:"size:100;not null;index:idx_risk_active"`
	Enabled    bool   `gorm:"not null;index:idx_risk_active"`
	Version    uint   `gorm:"not null"`
	Name       string `gorm:"size:120;not null"`
	Definition string `gorm:"type:text;not null"`
}

func (Policy) TableName() string { return "risk_policies" }
