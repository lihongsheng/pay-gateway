package persistence

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	"github.com/lihongsheng/pay-gateway/plugin/payment/enum"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"github.com/lihongsheng/payment-sdk/enum/refund"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type capture struct {
	count int
	fail  bool
}

func (c *capture) Publish(_ context.Context, topic, key string, body []byte, _ time.Duration) error {
	if c.fail || topic == "" || key == "" || len(body) == 0 {
		return errors.New("not confirmed")
	}
	c.count++
	return nil
}

// Run only in a disposable MySQL container with the six payment table schemas.
func TestOrderPhase1(t *testing.T) {
	if os.Getenv("PAYMENT_REHEARSAL") != "1" {
		t.Skip("requires isolated rehearsal database")
	}
	db, err := gorm.Open(mysql.Open("root:"+os.Getenv("MYSQL_ROOT_PASSWORD")+"@unix(/var/run/mysqld/mysqld.sock)/rehearsal?parseTime=true"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent), DisableForeignKeyConstraintWhenMigrating: true})
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(err)
	must(db.AutoMigrate(&model.OrderOutbox{}, &model.EventProcessRecord{}))
	must(EnsureOrderIndexes(db))
	must(EnsureOrderIndexes(db))
	ctx := context.Background()
	p := NewPaymentOrderRepo(db, nil)
	r := NewRefundRepo(db, nil)
	now := time.Now().UTC().Truncate(time.Second)
	id := fmt.Sprint(time.Now().UnixNano())
	order := func(mch string) *entity.PaymentOrder {
		return &entity.PaymentOrder{Status: payment.Status_Created, MchNo: mch, AppNo: "app", OrderNo: id, TradeNo: mch + id, Currency: "CNY", PaymentAmount: 100, CreatedAt: now, PaymentOrderProducts: []entity.Product{{ProductName: mch, Quantity: 1}}}
	}
	var wg sync.WaitGroup
	winners := make(chan *entity.PaymentOrder, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			o := order("one")
			if p.Save(ctx, o) == nil && p.Reserve(ctx, o) == nil {
				winners <- o
			}
		}()
	}
	wg.Wait()
	if len(winners) != 1 {
		t.Fatalf("payment winners %d", len(winners))
	}
	o := <-winners
	if o.ID == 0 {
		t.Fatal("no ID")
	}
	bad := *o
	bad.MchNo = "foreign"
	if !errors.Is(p.UpdateStatus(ctx, &bad, payment.Status_Pending, map[string]interface{}{"status": payment.Status_Success}), ErrOrderChanged) {
		t.Fatal("foreign update")
	}
	other := order("two")
	must(p.Save(ctx, other))
	must(p.Reserve(ctx, other))
	got, err := p.GetModel(ctx, public.QueryPaymentRequest{MchNo: o.MchNo, AppNo: o.AppNo, OrderNo: id}, nil)
	must(err)
	if got == nil || len(got.PaymentOrderProducts) != 1 || got.PaymentOrderProducts[0].ProductName != "one" {
		t.Fatal("product isolation")
	}
	update := map[string]interface{}{"status": payment.Status_Success}
	must(p.UpdateStatus(ctx, o, payment.Status_Pending, update))
	if !errors.Is(p.UpdateStatus(ctx, o, payment.Status_Pending, update), ErrOrderChanged) {
		t.Fatal("stale state accepted")
	}
	refunds := make(chan *model.RefundOrder, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			m := &model.RefundOrder{MchNo: o.MchNo, AppNo: o.AppNo, OrderNo: id, TradeNo: o.TradeNo, RefundNo: fmt.Sprint(id, i), RefundTradeNo: fmt.Sprint(id, i), RefundAmount: 60, Currency: "CNY", Status: int64(refund.Status_Created)}
			if created, e := r.Reserve(ctx, m); created {
				refunds <- m
			} else if !errors.Is(e, ErrRefundLimit) {
				t.Error(e)
			}
		}()
	}
	wg.Wait()
	if len(refunds) != 1 {
		t.Fatalf("refund winners %d", len(refunds))
	}
	m := <-refunds
	if created, e := r.Reserve(ctx, m); created || e != nil {
		t.Fatal("duplicate refund", e)
	}
	m.Status = int64(refund.Status_Success)
	must(r.Save(ctx, m))
	sink := &capture{fail: true}
	if Dispatch(ctx, db, sink, "pay", "refund") == nil {
		t.Fatal("missing publish failure")
	}
	must(db.Model(&model.OrderOutbox{}).Where("available_at > ?", now).Update("available_at", now).Error)
	sink.fail = false
	must(Dispatch(ctx, db, sink, "pay", "refund"))
	// 两笔支付各有建单、占单事件，另有支付和退款成功事件。
	if sink.count != 6 {
		t.Fatalf("expected 6 outbox records, got %d", sink.count)
	}
	second := order("one")
	second.OrderNo += "2"
	second.TradeNo += "2"
	must(p.Save(ctx, second))
	must(p.Reserve(ctx, second))
	q := &dto.SearchRequest{UseCursor: true, PageSize: 1, MchNo: "one", StartTime: now, EndTime: now.Add(time.Second)}
	page, e := p.SearchModel(ctx, q)
	must(e)
	if len(page) != 1 || page[0].ID != second.ID {
		t.Fatal("cursor order")
	}
	q.BeforeID = second.ID
	q.BeforeTime = now
	page, e = p.SearchModel(ctx, q)
	must(e)
	if len(page) != 1 || page[0].ID != o.ID {
		t.Fatal("cursor tie")
	}
	must(Dispatch(ctx, db, sink, "pay", "refund"))
	n := NewNotifyRepo(db)
	for _, d := range []int{2, 1, 1} {
		ts := now.Add(time.Duration(d) * time.Second)
		must(p.SavePaymentExpireRecord(ctx, &model.PaymentExpireRecord{ExpireTime: ts, OrderNo: id}))
		must(n.Save(ctx, &model.NotifyRecord{OutNo: id, LastNotifyTime: ts, NotifyStatus: int64(enum.NotifyStatus_Init), NotifyType: int64(enum.NotifyType_Payment)}))
	}
	end := now.Add(3 * time.Second)
	a, e := p.GetPaymentExpireRecord(ctx, now, end, 2, now, 0)
	must(e)
	if len(a) != 2 {
		t.Fatal("first expiry page")
	}
	b, e := p.GetPaymentExpireRecord(ctx, now, end, 2, a[1].ExpireTime, a[1].ID)
	must(e)
	if len(b) != 1 || b[0].ID >= a[0].ID {
		t.Fatal("expiry cursor")
	}
	c, e := n.GetRetry(ctx, now, end, now, 0, 2, enum.NotifyType_Payment)
	must(e)
	if len(c) != 2 {
		t.Fatal("first notify page")
	}
	d, e := n.GetRetry(ctx, now, end, c[1].LastNotifyTime, c[1].ID, 2, enum.NotifyType_Payment)
	must(e)
	if len(d) != 1 || d[0].ID >= c[0].ID {
		t.Fatal("notify cursor")
	}
}
