package service

import (
	"testing"

	"github.com/lihongsheng/pay-gateway/internal/testkit"
	"github.com/lihongsheng/pay-gateway/plugin/example/dto"
	"github.com/lihongsheng/pay-gateway/plugin/example/repo"
	"github.com/lihongsheng/pay-gateway/plugin/example/repo/model"
	"github.com/stretchr/testify/require"
)

func TestNoteService(t *testing.T) {
	db := testkit.SQLite(t, &model.Note{})
	svc := NewNoteService(repo.NewNoteRepo(db))
	req := dto.NoteCreateReq{Title: "test", Content: "正文"}
	n, err := svc.Create(req)
	require.NoError(t, err)
	require.Equal(t, req.Title, n.Title)
	require.Equal(t, req.Content, n.Content)
	rows, err := svc.List()
	require.NoError(t, err)
	require.Equal(t, []model.Note{*n}, rows)
	require.NoError(t, svc.Delete(n.ID))
	rows, err = svc.List()
	require.NoError(t, err)
	require.Empty(t, rows)
	require.NoError(t, db.Migrator().DropTable(&model.Note{}))
	_, err = svc.List()
	require.Error(t, err)
	require.Error(t, svc.Delete(n.ID))
	n, err = svc.Create(req)
	require.Error(t, err)
	require.Nil(t, n)
}
