package persistence

import (
	"testing"

	"github.com/lihongsheng/pay-gateway/internal/testkit"
	"github.com/lihongsheng/pay-gateway/plugin/risk/domain/entity"
	"github.com/lihongsheng/pay-gateway/plugin/risk/repo"
	"github.com/lihongsheng/pay-gateway/plugin/risk/repo/model"
	"github.com/lihongsheng/pay-gateway/shared/rules"
	"github.com/stretchr/testify/require"
)

func TestPolicyVisibilityAndVersions(t *testing.T) {
	ctx := t.Context()
	var store repo.Store = Store{DB: testkit.SQLite(t, &model.Policy{})}
	p := entity.Policy{Merchant: "m", App: "a", Name: "velocity", Definition: []byte(`{"engine":"expr"}`)}
	require.NoError(t, store.Save(ctx, p))
	all, err := store.List(ctx, "", "")
	require.NoError(t, err)
	require.Len(t, all, 1)
	require.False(t, all[0].Enabled)
	require.EqualValues(t, 1, all[0].Version)
	id := all[0].ID
	require.NoError(t, store.Toggle(ctx, id, 1, true))
	require.Error(t, store.Toggle(ctx, id, 1, false))
	for _, scope := range [][2]string{{"m", "b"}, {"other", "a"}} {
		rows, err := store.List(ctx, scope[0], scope[1])
		require.NoError(t, err)
		require.Empty(t, rows)
	}
	rows, err := store.List(ctx, "m", "a")
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.EqualValues(t, 2, rows[0].Version)
	require.Error(t, store.Save(ctx, rows[0]))
}

func TestCaseRetryAndReview(t *testing.T) {
	ctx := t.Context()
	store := Store{DB: testkit.SQLite(t, &model.Case{})}
	c := entity.Case{Merchant: "m", App: "a", OrderNo: "order", Status: "pending", AmountMinor: 100}
	first, err := store.Record(ctx, c)
	require.NoError(t, err)
	duplicate, err := store.Record(ctx, c)
	require.NoError(t, err)
	require.Equal(t, first.ID, duplicate.ID)
	c.PreviousID = first.ID
	latest, err := store.Record(ctx, c)
	require.NoError(t, err)
	require.NotEqual(t, first.ID, latest.ID)
	require.Error(t, store.Review(ctx, first.ID, 7, "approved"))
	require.NoError(t, store.Review(ctx, latest.ID, 7, "rejected"))
	c.PreviousID = latest.ID
	blocked, err := store.Record(ctx, c)
	require.NoError(t, err)
	require.Equal(t, latest.ID, blocked.ID)
	require.Equal(t, "rejected", blocked.Status)
	require.EqualValues(t, 7, blocked.Reviewer)
	cases, total, err := store.Cases(ctx, "ord", 1)
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Len(t, cases, 2)
	require.Equal(t, "superseded", cases[1].Status)
	other, err := store.Lookup(ctx, rules.RiskRequest{Merchant: "other", App: "a", OrderNo: "order"})
	require.NoError(t, err)
	require.Nil(t, other)
}
