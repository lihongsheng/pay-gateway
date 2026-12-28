package persistence

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/lihongsheng/pay-gateway/internal/testkit"
	"github.com/lihongsheng/pay-gateway/plugin/payment/enum"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo"
	"github.com/lihongsheng/pay-gateway/plugin/payment/repo/model"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestNotificationClaimAndRetry(t *testing.T) {
	ctx := t.Context()
	r := NewNotifyRepo(testkit.SQLite(t, &model.NotifyRecord{}))
	due := time.Now().Add(-24 * time.Hour).Truncate(time.Second)
	kind := enum.NotifyType_Payment
	record := &model.NotifyRecord{
		ID:             5,
		MchNo:          "m",
		AppNo:          "a",
		OutNo:          "o",
		NotifyType:     int64(kind),
		NotifyStatus:   int64(enum.NotifyStatus_Init),
		LastNotifyTime: due,
	}
	require.NoError(t, r.Save(ctx, record))
	got, err := r.Get(ctx, "m", "a", kind, "o")
	require.NoError(t, err)
	require.Equal(t, record.ID, got.ID)
	_, err = r.Get(ctx, "other", "a", kind, "o")
	require.ErrorIs(t, err, repo.ErrNotFound)
	claim := func(m string, count int, want bool) {
		t.Helper()
		ok, err := r.Claim(ctx, record.ID, kind, count, m, "a", "o")
		require.NoError(t, err)
		require.Equal(t, want, ok)
	}
	claim("other", 0, false)
	claim("m", 0, true)
	claim("m", 0, false)
	require.NoError(t, r.Retry(ctx, record.ID, due))
	start, end := due.Add(-time.Second), due.Add(time.Second)
	rows, err := r.GetRetry(ctx, start, end, start, 0, 10, kind)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.EqualValues(t, 1, rows[0].NotifyCount)
	rows, err = r.GetRetry(ctx, start, end, due, record.ID, 10, kind)
	require.NoError(t, err)
	require.Empty(t, rows)
	claim("m", 0, false)
	require.NoError(t, r.UpdateStatus(ctx, record.ID, enum.NotifyStatus_Success, "ok"))
	claim("m", 1, false)
	count, err := r.CountRetry(ctx, start, end, kind)
	require.NoError(t, err)
	require.Zero(t, count)
	got, err = r.GetById(ctx, record.ID)
	require.NoError(t, err)
	require.Equal(t, "ok", got.ResResult)
	require.NoError(t, r.Delete(ctx, time.Now().Add(time.Hour)))
	_, err = r.GetById(ctx, record.ID)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

func TestEventRecordTransactionBoundary(t *testing.T) {
	ctx := t.Context()
	db := testkit.SQLite(t, &model.EventProcessRecord{})
	r := NewEventRecordRepo(db)
	unit := UnitOfWork{DB: db}
	save := func(c context.Context) error {
		return r.Save(c, &model.EventProcessRecord{EventID: "e", EventType: "payment", Consumer: "stats"})
	}
	require.ErrorIs(t, save(ctx), errNoTransaction)
	failed := errors.New("roll back")
	err := unit.Within(ctx, func(c context.Context) error {
		if err := unit.Within(c, save); err != nil {
			return err
		}
		return failed
	})
	require.ErrorIs(t, err, failed)
	_, err = r.Get(ctx, "e", "payment", "stats")
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	require.NoError(t, unit.Within(ctx, save))
	_, err = r.Get(ctx, "e", "payment", "stats")
	require.NoError(t, err)
	_, err = r.Get(ctx, "e", "payment", "other")
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	require.NoError(t, r.Delete(ctx, time.Now().Add(time.Hour)))
	_, err = r.Get(ctx, "e", "payment", "stats")
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}
