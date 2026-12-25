package persistence

import (
	"context"
	"errors"
	"testing"

	"github.com/lihongsheng/pay-gateway/plugin/payment/contract"
)

type unavailable struct{ err error }

func (u unavailable) Enabled(context.Context, string, string) ([]contract.Account, error) {
	return nil, u.err
}
func TestAccountDirectory(t *testing.T) {
	ctx := context.Background()
	var a Accounts
	if list, err := a.Available(ctx, "m", "a", 0); err != nil || list == nil || len(list) != 0 {
		t.Fatalf("optional provider: %v %v", list, err)
	}
	failure := errors.New("unavailable")
	a.Directory = unavailable{failure}
	if _, err := a.Available(ctx, "", "a", 0); err == nil || errors.Is(err, failure) {
		t.Fatal("missing merchant should stop lookup")
	}
	if _, err := a.Available(ctx, "m", "a", 0); !errors.Is(err, failure) {
		t.Fatalf("lost provider error: %v", err)
	}
}
func TestBoundAccounts(t *testing.T) {
	accounts := []contract.Account{{Number: "one"}, {Number: "two", Name: "second", Channel: "Fuiou"}}
	list, err := filterAccounts(accounts, []string{`{"mode":"SPECIFY_ACCOUNT","accounts":["one"]}`})
	if err != nil || len(list) != 1 || list[0].AccountNo != "two" || list[0].AccountName != "second" || list[0].Channel != "Fuiou" {
		t.Fatal(list, err)
	}
	if _, err := filterAccounts(accounts, []string{"{"}); err == nil {
		t.Fatal("malformed binding ignored")
	}
}
