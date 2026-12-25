package persistence

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/lihongsheng/pay-gateway/internal/testkit"
	"github.com/stretchr/testify/require"
)

type publisherFunc func(string, string, []byte, time.Duration) error

func (p publisherFunc) Publish(_ context.Context, topic, key string, body []byte, delay time.Duration) error {
	return p(topic, key, body, delay)
}

func TestDispatchOutbox(t *testing.T) {
	unconfirmed := errors.New("not confirmed by broker")
	for _, tc := range []struct {
		name, kind, topic string
		claimed           int64
		publishErr        error
	}{
		{"payment confirmed", "payment", "payments", 1, nil},
		{"refund confirmed", "refund", "refunds", 1, nil},
		{"another worker claimed the event", "payment", "", 0, nil},
		{"unconfirmed event retained", "payment", "payments", 1, unconfirmed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, sql := testkit.MySQL(t)
			body := []byte(`{"order_no":"o"}`)
			sql.ExpectQuery("SELECT .* FROM .payment_order_outbox. WHERE available_at <= .* ORDER BY available_at,id LIMIT").
				WithArgs(sqlmock.AnyArg(), 100).
				WillReturnRows(sqlmock.NewRows([]string{"id", "event_id", "kind", "payload"}).AddRow(9, "event-9", tc.kind, body))
			sql.ExpectBegin()
			sql.ExpectExec("UPDATE .payment_order_outbox. SET .available_at.=.* WHERE id=.* AND available_at<=").
				WithArgs(sqlmock.AnyArg(), 9, sqlmock.AnyArg()).WillReturnResult(sqlmock.NewResult(0, tc.claimed))
			sql.ExpectCommit()
			calls := 0
			publisher := publisherFunc(func(topic, key string, payload []byte, delay time.Duration) error {
				calls++
				require.Equal(t, tc.topic, topic)
				require.Equal(t, "event-9", key)
				require.Equal(t, body, payload)
				require.Zero(t, delay)
				// Only a confirmed publish may delete the leased row.
				if tc.publishErr == nil {
					sql.ExpectBegin()
					sql.ExpectExec("DELETE FROM .payment_order_outbox. WHERE .*id. =").WithArgs(9).WillReturnResult(sqlmock.NewResult(0, 1))
					sql.ExpectCommit()
				}
				return tc.publishErr
			})
			err := Dispatch(t.Context(), db, publisher, "payments", "refunds")
			require.ErrorIs(t, err, tc.publishErr)
			require.Equal(t, int(tc.claimed), calls)
		})
	}
}
