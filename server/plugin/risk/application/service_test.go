package application_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/lihongsheng/pay-gateway/plugin/risk/application"
	"github.com/lihongsheng/pay-gateway/plugin/risk/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/risk/infrastructure/persistence"
	"github.com/lihongsheng/pay-gateway/plugin/risk/repo/model"
	"github.com/lihongsheng/pay-gateway/shared/rules"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type data struct {
	count int64
	err   error
	calls int
}

func (d *data) Applications(context.Context) ([]rules.Application, error) {
	return []rules.Application{{Merchant: "m", App: "a"}}, nil
}
func (d *data) FailedOrders(context.Context, rules.RiskRequest) (int64, error) {
	d.calls++
	return d.count, d.err
}
func setup(t *testing.T) (*application.Service, *data, rules.RiskRequest) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	pool, _ := db.DB()
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() { pool.Close() })
	if err = db.AutoMigrate(&model.Policy{}, &model.Case{}); err != nil {
		t.Fatal(err)
	}
	source := &data{count: 5}
	return &application.Service{Data: source, Store: persistence.Store{DB: db}}, source, rules.RiskRequest{Merchant: "m", App: "a", OrderNo: "o", AmountMinor: 100, Currency: "CNY", At: time.Now()}
}

const definition = `{"schemaVersion":1,"engine":"expr","engineVersion":"v1","scene":"risk","rules":{"condition":"AND","rules":[{"id":"risk.failed_10m","operator":"greater_or_equal","value":5}]},"action":{"type":"review","reason":"threshold"}}`

func add(t *testing.T, s *application.Service, raw string) {
	t.Helper()
	ctx := context.Background()
	p := entity.Policy{Merchant: "m", App: "a", Name: "test", Definition: []byte(raw), Enabled: true}
	if err := s.Save(ctx, p); err != nil {
		t.Fatal(err)
	}
	rows, err := s.Store.List(ctx, "", "")
	if err != nil || len(rows) == 0 || rows[0].Enabled {
		t.Fatal(rows, err)
	}
	if err = s.Toggle(ctx, rows[0].ID, 1, true); err != nil {
		t.Fatal(err)
	}
	if s.Toggle(ctx, rows[0].ID, 1, false) == nil {
		t.Fatal("stale change accepted")
	}
}
func TestReviewWorkflow(t *testing.T) {
	s, data, q := setup(t)
	ctx := context.Background()
	add(t, s, definition)
	other := q
	other.Merchant = "other"
	if d, err := s.Check(ctx, other); err != nil || d.Status != rules.Miss || data.calls != 0 {
		t.Fatal(d, err)
	}
	check := func(action string) {
		t.Helper()
		d, err := s.Check(ctx, q)
		if err != nil || d.Action == nil || d.Action.Type != action {
			t.Fatal(d, err)
		}
	}
	check("review")
	check("review")
	rows, n, err := s.Store.Cases(ctx, "o", 1)
	if err != nil || n != 1 || len(rows) != 1 {
		t.Fatal(n, err)
	}
	if err = s.Store.Review(ctx, rows[0].ID, 9, "approved"); err != nil {
		t.Fatal(err)
	}
	if s.Store.Review(ctx, rows[0].ID, 10, "rejected") == nil {
		t.Fatal("review changed twice")
	}
	check("approved")
	changed := q
	changed.AmountMinor++
	if _, err = s.Check(ctx, changed); err == nil {
		t.Fatal("reused approval for different amount")
	}
	add(t, s, strings.Replace(definition, "expr", "builtin", 1))
	check("review")
	add(t, s, strings.Replace(definition, "review", "deny", 1))
	check("deny")
	rows, n, err = s.Store.Cases(ctx, "", 1)
	if err != nil || n != 3 || rows[0].Status != "denied" || rows[1].Status != "superseded" || rows[2].Reviewer != 9 {
		t.Fatal(rows, err)
	}
	data.count = 0
	check("deny")
}
func TestRiskFailure(t *testing.T) {
	s, data, q := setup(t)
	ctx := context.Background()
	add(t, s, definition)
	data.err = errors.New("unavailable")
	if d, err := s.Check(ctx, q); err == nil || d.Status != rules.Failed {
		t.Fatal(d, err)
	}
	if err := s.Save(ctx, entity.Policy{Merchant: "other", App: "a", Name: "bad", Definition: []byte(definition)}); err == nil {
		t.Fatal("foreign app")
	}
}

func TestCountryDeviceRisk(t *testing.T) {
	svc, _, q := setup(t)
	add(t, svc, strings.Replace(definition, `{"id":"risk.failed_10m","operator":"greater_or_equal","value":5}`, `{"id":"country","operator":"equal","value":"CN"},{"id":"device","operator":"in","value":["Wechat","APP"]}`, 1))
	q.Country = "CN"
	q.Device = "Wechat"
	result, err := svc.Check(context.Background(), q)
	if err != nil || result.Status != rules.Hit || result.Action == nil || result.Action.Type != "review" {
		t.Fatal(result, err)
	}

	changed := q
	changed.Device = "PC"
	if _, err := svc.Check(context.Background(), changed); err == nil {
		t.Fatal("review reused across devices")
	}
	changed = q
	changed.Country = "US"
	if _, err := svc.Check(context.Background(), changed); err == nil {
		t.Fatal("review reused across countries")
	}
}
