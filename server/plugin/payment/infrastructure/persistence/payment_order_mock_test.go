package persistence

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"
	"github.com/lihongsheng/pay-gateway/internal/testkit"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/payment/domain/event"
	"github.com/lihongsheng/pay-gateway/plugin/payment/dto/public"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"github.com/lihongsheng/payment-sdk/enum/payment"
	"github.com/stretchr/testify/require"
)

const selectOrderSQL = "SELECT .* FROM .payment_order. WHERE .?mch_no = .* and app_no = .* AND order_no = .* ORDER BY id DESC"

func TestOrderCacheMySQLFallback(t *testing.T) {
	db, sql := testkit.MySQL(t)
	client, cache := testkit.Redis(t)
	orders := NewPaymentOrderRepo(db, client)
	q := public.QueryPaymentRequest{MchNo: "m", AppNo: "a", OrderNo: "o"}
	const key = "order:m:a:o:"
	ctx := t.Context()
	read := func(status payment.Status) {
		t.Helper()
		order, err := orders.GetOrderWithCache(ctx, q)
		require.NoError(t, err)
		require.Equal(t, int64(42), order.ID)
		require.Equal(t, status, order.Status)
		require.Equal(t, int64(1234), order.PaymentAmount)
	}
	expectRead := func(status payment.Status) {
		sql.ExpectQuery(selectOrderSQL).WithArgs("m", "a", "o", 1).WillReturnRows(sqlmock.NewRows([]string{"id", "mch_no", "app_no", "order_no", "payment_amount", "status"}).AddRow(42, "m", "a", "o", 1234, status))
	}
	expectRead(payment.Status_Created)
	read(payment.Status_Created)
	require.Equal(t, 10*time.Minute, cache.TTL(key))
	read(payment.Status_Created) // No second SQL query.
	cache.FastForward(10 * time.Minute)
	expectRead(payment.Status_Success)
	read(payment.Status_Success)

	require.NoError(t, cache.Set(key, "not-json"))
	expectRead(payment.Status_Success)
	read(payment.Status_Success)
	cache.SetError("ERR cache unavailable")
	expectRead(payment.Status_Success)
	read(payment.Status_Success)
}

func TestOrderQueryErrorsNotCached(t *testing.T) {
	db, sql := testkit.MySQL(t)
	client, cache := testkit.Redis(t)
	orders := NewPaymentOrderRepo(db, client)
	q := public.QueryPaymentRequest{MchNo: "m", AppNo: "a", OrderNo: "absent"}
	unavailable := errors.New("database unavailable")
	sql.ExpectQuery(selectOrderSQL).WithArgs("m", "a", "absent", 1).WillReturnRows(sqlmock.NewRows([]string{"id"}))
	sql.ExpectQuery(selectOrderSQL).WithArgs("m", "a", "absent", 1).WillReturnError(unavailable)
	for _, want := range []error{repo.ErrNotFound, unavailable} {
		order, err := orders.GetOrderWithCache(t.Context(), q)
		require.Nil(t, order)
		require.ErrorIs(t, err, want)
		require.Empty(t, cache.Keys())
	}
}

type pendingEvent struct{}

func (pendingEvent) Match(value driver.Value) bool {
	body, ok := value.([]byte)
	var msg event.PaymentOrderStatusEvent
	return ok && json.Unmarshal(body, &msg) == nil && msg.ID == 42 && msg.MchNo == "m" && msg.AppNo == "a" && msg.OrderNo == "o" && msg.OldStatus == payment.Status_Created && msg.NewStatus == payment.Status_Pending && msg.Amount == 1234
}

func TestReserveOrderTransaction(t *testing.T) {
	outboxErr := errors.New("outbox unavailable")
	for _, tc := range []struct {
		name string
		rows int64
		want error
	}{
		{"commit", 1, nil}, {"concurrent change", 0, repo.ErrOrderChanged}, {"outbox rollback", 1, outboxErr},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, sql := testkit.MySQL(t)
			client, cache := testkit.Redis(t)
			orders := NewPaymentOrderRepo(db, client)
			order := &entity.PaymentOrder{ID: 42, MchNo: "m", AppNo: "a", OrderNo: "o", TradeNo: "tr", PaymentAccountNo: "acc", PaymentAmount: 1234, Status: payment.Status_Created, PaymentMethod: payment.Payment_Wechat, PaymentProduct: payment.PaymentProduct_JSAPI}
			for _, key := range []string{"order:m:a:o:tr", "order:m:a:o:", "order:m:a::tr", "order:other:a:o:"} {
				require.NoError(t, cache.Set(key, "old"))
			}
			sql.ExpectBegin()
			sql.ExpectExec("UPDATE .payment_order. SET .* WHERE mch_no=.* AND app_no=.* AND id=.* AND status=").
				WithArgs("", "acc", "Wechat", "JSAPI", payment.Status_Pending, "", sqlmock.AnyArg(), "m", "a", 42, payment.Status_Created).
				WillReturnResult(sqlmock.NewResult(0, tc.rows))
			if tc.rows == 1 {
				insert := sql.ExpectExec("INSERT INTO .payment_order_outbox.").WithArgs("m", fmt.Sprintf("tr_%d", payment.Status_Pending), "payment", pendingEvent{}, sqlmock.AnyArg(), sqlmock.AnyArg())
				if tc.want != nil {
					insert.WillReturnError(tc.want)
				} else {
					insert.WillReturnResult(sqlmock.NewResult(1, 1))
				}
			}
			if tc.want != nil {
				sql.ExpectRollback()
			} else {
				sql.ExpectCommit()
			}
			err := orders.Reserve(t.Context(), order)
			if tc.want != nil {
				require.ErrorIs(t, err, tc.want)
				require.Equal(t, payment.Status_Created, order.Status)
			} else {
				require.NoError(t, err)
				require.Equal(t, payment.Status_Pending, order.Status)
				require.ErrorIs(t, orders.Reserve(t.Context(), order), repo.ErrOrderChanged)
			}
			require.Equal(t, []string{"order:other:a:o:"}, cache.Keys())
		})
	}
}

func TestSaveMySQLErrors(t *testing.T) {
	for _, code := range []uint16{1062, 1213} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			db, sql := testkit.MySQL(t)
			cause := &mysql.MySQLError{Number: code}
			sql.ExpectBegin()
			sql.ExpectExec("INSERT INTO .payment_order.").WillReturnError(cause)
			sql.ExpectRollback()
			order := &entity.PaymentOrder{MchNo: "m", AppNo: "a", OrderNo: "o", TradeNo: "tr"}
			orders := NewPaymentOrderRepo(db, nil)
			require.ErrorIs(t, orders.Reserve(t.Context(), order), repo.ErrOrderChanged)
			err := orders.Save(t.Context(), order)
			if code == 1062 {
				require.ErrorIs(t, err, repo.ErrOrderChanged)
			} else {
				require.ErrorIs(t, err, cause)
			}
			require.Zero(t, order.ID)
		})
	}
}
