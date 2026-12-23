package persistence

import (
	"context"
	"fmt"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/stretchr/testify/assert"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"os"
	"testing"
	"time"
)

func statisticsDB(t *testing.T) *gorm.DB {
	t.Helper()
	if os.Getenv("PAYMENT_STATISTICS_REHEARSAL") != "1" {
		t.Skip("requires local disposable rehearsal database")
	}
	db, err := gorm.Open(mysql.Open("root:" + os.Getenv("MYSQL_ROOT_PASSWORD") + "@unix(/var/run/mysqld/mysqld.sock)/rehearsal?parseTime=true"))
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close() })
	return db
}
func TestStatisticsRequireTransaction(t *testing.T) {
	if err := NewTradeStaticsRepo(nil).Save(context.Background(), &model.TradeStatistic{}); err != errNoTransaction {
		t.Fatalf("expected missing transaction, got %v", err)
	}
}
func TestTradeStaticsRepoImpl_Save(t *testing.T) {
	db := statisticsDB(t)
	// 关键：指定时区解析时间（比如东八区）
	loc, _ := time.LoadLocation("Asia/Shanghai") // 东八区
	// 方式1：带时区解析
	tt, _ := time.ParseInLocation(time.DateTime, "2026-02-27 16:36:39", loc)
	tradeStaticsRepo := NewTradeStaticsRepo(db)
	fmt.Println(tt)
	d := &model.TradeStatistic{
		ID:            0,
		AppNo:         "A4966c7e946c00",
		AccountNo:     "P4966c7e946c00",
		MchNo:         "M4954d4475f800",
		StatisticDate: tt,
		TotalOrder:    0,
		SuccessOrder:  1,
		TotalAmount:   0,
		SuccessAmount: 1,
		RefundOrder:   0,
		RefundAmount:  0,
	}
	err := (UnitOfWork{DB: db}).Within(context.Background(), func(ctx context.Context) error { return tradeStaticsRepo.Save(ctx, d) })
	assert.NoError(t, err)
}

func TestTradeStaticsRepoImpl_Get(t *testing.T) {
	db := statisticsDB(t)
	tradeStaticsRepo := NewTradeStaticsRepo(db)
	d, err := tradeStaticsRepo.Get(context.Background(), "M4954d4475f800", "A4966c7e946c00", time.Now().Add(-time.Hour*24*7), time.Now())
	assert.NoError(t, err)
	fmt.Println(d)
}

func TestTradeStaticsRepoImpl_CountGroup(t *testing.T) {
	db := statisticsDB(t)
	tradeStaticsRepo := NewTradeStaticsRepo(db)
	d, err := tradeStaticsRepo.CountGroup(context.Background(), time.Now().Add(-time.Hour*24*7), time.Now())
	assert.NoError(t, err)
	fmt.Println(fmt.Sprintf("d: %+v", d))
	if len(d) > 0 {
		fmt.Println(fmt.Sprintf("d[0]: %+v", d[0]))
	}
}
