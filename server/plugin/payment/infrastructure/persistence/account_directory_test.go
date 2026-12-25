package persistence_test

import (
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/lihongsheng/pay-gateway/internal/testkit"
	"github.com/lihongsheng/pay-gateway/plugin/payment/contract"
	"github.com/lihongsheng/pay-gateway/plugin/payment/enum"
	"github.com/lihongsheng/pay-gateway/plugin/payment/infrastructure/persistence"
	"github.com/stretchr/testify/require"
)

func TestEnabledPaymentAccountDirectory(t *testing.T) {
	db, mock := testkit.MySQL(t)
	directory := persistence.Accounts{DB: db}
	_, err := directory.Enabled(t.Context(), "", "app")
	require.Error(t, err)
	_, err = directory.Enabled(t.Context(), "merchant", "")
	require.Error(t, err)
	mock.ExpectQuery(`SELECT account_no AS number, name, channel FROM .payment_account. WHERE mch_no = .* AND app_no = .* AND status = .* ORDER BY id DESC`).
		WithArgs("merchant", "app", enum.Status_Up).
		WillReturnRows(sqlmock.NewRows([]string{"number", "name", "channel"}).AddRow("A1", "store", "Fuiou"))
	accounts, err := directory.Enabled(t.Context(), "merchant", "app")
	require.NoError(t, err)
	require.Equal(t, []contract.Account{{Number: "A1", Name: "store", Channel: "Fuiou"}}, accounts)
}
