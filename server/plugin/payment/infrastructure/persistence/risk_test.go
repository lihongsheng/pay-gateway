package persistence

import (
	"context"
	"github.com/lihongsheng/pay-gateway/shared/rules"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"testing"
	"time"
)

func TestRiskFailureWindow(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	pool, _ := db.DB()
	defer pool.Close()
	if err = db.Exec("CREATE TABLE payment_order (mch_no TEXT,app_no TEXT, order_no TEXT, created_at DATETIME, status INTEGER)").Error; err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	add := func(m, a, no string, age time.Duration, status payment.Status) {
		t.Helper()
		if err := db.Exec("INSERT INTO payment_order VALUES (?,?,?,?,?)", m, a, no, now.Add(-age), status).Error; err != nil {
			t.Fatal(err)
		}
	}
	add("m", "a", "failed", 10*time.Minute, payment.Status_Failed)
	add("m", "a", "temp", time.Minute, payment.Status_TempFailed)
	add("other", "a", "other", time.Minute, payment.Status_Failed)
	add("m", "other", "other", time.Minute, payment.Status_Failed)
	add("m", "a", "current", time.Minute, payment.Status_Failed)
	add("m", "a", "expired", 11*time.Minute, payment.Status_Failed)
	add("m", "a", "success", time.Minute, payment.Status_Success)
	add("m", "a", "future", 0, payment.Status_Failed)
	count, err := (RiskData{DB: db}).FailedOrders(context.Background(), rules.RiskRequest{Merchant: "m", App: "a", OrderNo: "current", At: now})
	if err != nil || count != 2 {
		t.Fatal(count, err)
	}
}
