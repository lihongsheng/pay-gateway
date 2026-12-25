package persistence

import (
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/lihongsheng/pay-gateway/internal/testkit"
	"github.com/lihongsheng/pay-gateway/plugin/risk/domain/entity"
	"github.com/stretchr/testify/require"
)

func TestPolicyUpdateRequiresDisabledScopedVersion(t *testing.T) {
	db, sql := testkit.MySQL(t)
	store := Store{DB: db}
	policy := entity.Policy{ID: 7, Version: 2, Merchant: "m", App: "a", Name: "velocity", Definition: []byte(`{"engine":"expr"}`)}
	const query = "UPDATE .risk_policies. SET .* WHERE id=.* AND version=.* AND merchant=.* AND app=.* AND enabled="
	for _, rows := range []int64{1, 0} {
		sql.ExpectBegin()
		sql.ExpectExec(query).WithArgs(string(policy.Definition), "velocity", 3, 7, 2, "m", "a", false).WillReturnResult(sqlmock.NewResult(0, rows))
		sql.ExpectCommit()
		err := store.Save(t.Context(), policy)
		if rows == 0 {
			require.ErrorContains(t, err, "状态已变化")
		} else {
			require.NoError(t, err)
		}
	}
}

func TestReviewOnlyPendingOnce(t *testing.T) {
	db, sql := testkit.MySQL(t)
	store := Store{DB: db}
	require.ErrorContains(t, store.Review(t.Context(), 1, 0, "approved"), "参数无效")
	require.ErrorContains(t, store.Review(t.Context(), 1, 2, "pending"), "参数无效")
	const query = "UPDATE .risk_cases. SET .* WHERE id=.* AND status="
	for _, rows := range []int64{1, 0} {
		sql.ExpectBegin()
		sql.ExpectExec(query).WithArgs(sqlmock.AnyArg(), 2, "rejected", 1, "pending").WillReturnResult(sqlmock.NewResult(0, rows))
		sql.ExpectCommit()
		err := store.Review(t.Context(), 1, 2, "rejected")
		if rows == 0 {
			require.ErrorContains(t, err, "状态已变化")
		} else {
			require.NoError(t, err)
		}
	}
	unavailable := errors.New("failed to persist review")
	sql.ExpectBegin()
	sql.ExpectExec(query).WithArgs(sqlmock.AnyArg(), 2, "approved", 1, "pending").WillReturnError(unavailable)
	sql.ExpectRollback()
	require.ErrorIs(t, store.Review(t.Context(), 1, 2, "approved"), unavailable)
}
