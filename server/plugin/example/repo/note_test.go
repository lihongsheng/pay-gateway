package repo

import (
	"testing"

	"github.com/lihongsheng/pay-gateway/internal/testkit"
	"github.com/lihongsheng/pay-gateway/plugin/example/repo/model"
	"github.com/stretchr/testify/require"
)

func TestNoteLifecycle(t *testing.T) {
	r := NewNoteRepo(testkit.SQLite(t, &model.Note{}))
	first := model.Note{Title: "a", Content: "first"}
	second := model.Note{Title: "b", Content: "second"}
	require.NoError(t, r.Create(&first))
	require.NoError(t, r.Create(&second))
	require.NotZero(t, first.ID)
	require.NoError(t, r.Delete(first.ID))
	notes, err := r.List()
	require.NoError(t, err)
	require.Equal(t, []model.Note{second}, notes)
}
