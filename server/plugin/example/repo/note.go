// Package repo 封装示例插件的笔记存储操作。
package repo

import (
	exampleModel "github.com/lihongsheng/pay-gateway/plugin/example/repo/model"

	"gorm.io/gorm"
)

// NoteRepo 笔记仓储接口
type NoteRepo interface {
	// Create 写入笔记并将生成的主键回填到 n。
	Create(n *exampleModel.Note) error
	// Delete 按主键删除笔记，未匹配到记录时沿用数据库返回结果。
	Delete(id uint) error
	// List 读取全部笔记，查询失败返回错误。
	List() ([]exampleModel.Note, error)
}

// NewNoteRepo 构造 NoteRepo
func NewNoteRepo(db *gorm.DB) NoteRepo { return &noteRepo{db: db} }

type noteRepo struct{ db *gorm.DB }

func (r *noteRepo) Create(n *exampleModel.Note) error {
	return r.db.Create(n).Error
}

func (r *noteRepo) Delete(id uint) error {
	// 按主键直接删除，不预先读取笔记。未匹配到记录时沿用 GORM 的返回结果。
	return r.db.Delete(&exampleModel.Note{}, id).Error
}

func (r *noteRepo) List() ([]exampleModel.Note, error) {
	var list []exampleModel.Note
	if err := r.db.Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}
