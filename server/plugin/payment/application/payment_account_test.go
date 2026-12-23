package application

import (
	"context"
	"errors"
	"github.com/lihongsheng/pay-gateway/model/system"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/lihongsheng/payment-sdk/enum/channel"
	"testing"
)

type accountTx struct{ committed bool }

func (u *accountTx) Within(ctx context.Context, fn func(context.Context) error) error {
	err := fn(ctx)
	u.committed = err == nil
	return err
}

type appStub struct {
	repo.ApplicationRepo
	updated bool
}

func (a *appStub) GetByAppNo(context.Context, string) (*model.Application, error) {
	return &model.Application{MchNo: "m"}, nil
}
func (a *appStub) UpdateApplicationAccountVersion(context.Context, string, string) error {
	a.updated = true
	return nil
}

type merchantStub struct{ repo.MerchantReader }

func (merchantStub) GetByMchNo(context.Context, string) (*system.Merchant, error) {
	return &system.Merchant{}, nil
}

type channelStub struct{ repo.Channels }

func (channelStub) ValidateConfig(channel.Channel, string) error { return nil }

type accountStub struct {
	repo.PaymentAccountRepo
	failure   error
	refreshed bool
}

func (a *accountStub) Save(context.Context, *dto.PaymentAccountCreateRequest) error { return a.failure }
func (a *accountStub) RefreshAppAccountsCache(context.Context, string, string) error {
	a.refreshed = true
	return nil
}
func TestAccountSaveFailure(t *testing.T) {
	app, account, tx := &appStub{}, &accountStub{failure: errors.New("save failed")}, &accountTx{}
	service := NewPaymentAccountService(app, merchantStub{}, account, tx, channelStub{})
	req := &dto.PaymentAccountCreateRequest{Name: "name", AppNo: "app", Channel: "test", ChannelConfig: "{}", PaymentMethod: []dto.PaymentMethod{{}}}
	err := service.Save(context.Background(), req)
	if !errors.Is(err, account.failure) || app.updated || account.refreshed || tx.committed {
		t.Fatalf("save failure did not abort: %v", err)
	}
	account.failure = nil
	if err := service.Save(context.Background(), req); err != nil || !app.updated || !account.refreshed || !tx.committed {
		t.Fatalf("save failed: %v", err)
	}
}
