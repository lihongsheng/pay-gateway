package application

import (
	"context"
	"testing"

	"github.com/lihongsheng/pay-gateway/model/system"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/stretchr/testify/require"
)

type merchantLookup struct{ repo.MerchantReader }

func (merchantLookup) GetByMchNo(_ context.Context, no string) (*system.Merchant, error) {
	if no != "m" {
		return nil, repo.ErrNotFound
	}
	return &system.Merchant{MchNo: no}, nil
}

type appLookup struct {
	repo.ApplicationRepo
	merchant string
}

func (s appLookup) GetByAppNoFormCache(_ context.Context, no string) (*model.Application, error) {
	if no != "app" {
		return nil, repo.ErrNotFound
	}
	return &model.Application{AppNo: no, MchNo: s.merchant, PaymentTitle: "book"}, nil
}

type accountLookup struct{ repo.PaymentAccountRepo }

func (accountLookup) GetByAccountNoFormCache(_ context.Context, no string) (*entity.PaymentAccount, error) {
	if no != "account" {
		return nil, repo.ErrNotFound
	}
	return &entity.PaymentAccount{AppNo: "app", MchNo: "m", AccountNo: no}, nil
}

func TestGetByAccountNoUsesOwningApplication(t *testing.T) {
	svc := NewPaymentAccountService(appLookup{merchant: "m"}, merchantLookup{}, accountLookup{}, nil, nil)
	got, err := svc.GetByAccountNo(t.Context(), "account")
	require.NoError(t, err)
	require.Equal(t, "account", got.AccountNo)
	require.Equal(t, "app", got.AppNo)
	_, err = svc.GetByAccountNo(t.Context(), "missing")
	require.ErrorIs(t, err, repo.ErrNotFound)
	svc = NewPaymentAccountService(appLookup{merchant: "other"}, merchantLookup{}, accountLookup{}, nil, nil)
	_, err = svc.GetByAccountNo(t.Context(), "account")
	require.Error(t, err)
}
