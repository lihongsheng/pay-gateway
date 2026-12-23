package application

import (
	"context"
	"github.com/lihongsheng/pay-gateway/plugin/routing/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/routing/dto"
	"github.com/lihongsheng/pay-gateway/plugin/routing/repo"
	"testing"
)

type rulesStub struct{ repo.RoutingRuleRepo }

func (rulesStub) GetByID(context.Context, int64) (*entity.Rule, error) {
	return &entity.Rule{MchNo: "m", AppNo: "a"}, nil
}

type readerStub struct{ calls int }

func (r *readerStub) Available(_ context.Context, m, a string, id int64) ([]dto.AvailableAccount, error) {
	r.calls++
	if m != "m" || a != "a" {
		panic("wrong scope")
	}
	return []dto.AvailableAccount{{AccountNo: "allowed"}}, nil
}
func TestScopedAccounts(t *testing.T) {
	ctx := context.Background()
	reader := &readerStub{}
	svc := NewRoutingRuleService(reader, rulesStub{}, nil, nil)
	if _, err := svc.ListAvailableSingleAccounts(ctx, 1, "other", "a"); err == nil {
		t.Fatal("foreign rule accepted")
	}
	if _, err := svc.ListAvailableSingleAccounts(ctx, 0, "", "a"); err != nil || reader.calls != 0 {
		t.Fatal("unscoped lookup")
	}
	for _, id := range []int64{0, 1} {
		list, err := svc.ListAvailableSingleAccounts(ctx, id, "m", "a")
		if err != nil || len(list) != 1 || list[0].AccountNo != "allowed" {
			t.Fatal(list, err)
		}
	}
	req := &dto.RoutingRuleCreateRequest{MchNo: "other", ID: 1}
	if _, err := svc.Update(ctx, req); err == nil {
		t.Fatal("foreign update accepted")
	}
}
