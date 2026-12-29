// Package service 处理示例插件的笔记用例，通过仓储接口读写笔记。
package service

import (
	dtoExample "github.com/lihongsheng/pay-gateway/plugin/example/dto"
	repoExample "github.com/lihongsheng/pay-gateway/plugin/example/repo"
	exampleModel "github.com/lihongsheng/pay-gateway/plugin/example/repo/model"
)

// NoteService 笔记业务接口
type NoteService interface {
	// Create 根据标题和正文创建笔记，返回含主键的记录。
	Create(req dtoExample.NoteCreateReq) (*exampleModel.Note, error)
	// Delete 按笔记主键删除记录。
	Delete(id uint) error
	// List 返回当前笔记列表，不分页。
	List() ([]exampleModel.Note, error)
}

// NewNoteService 构造 NoteService
func NewNoteService(repo repoExample.NoteRepo) NoteService {
	return &noteService{repo: repo}
}

type noteService struct {
	repo repoExample.NoteRepo
}

// DefaultNote 包级单例
var DefaultNote NoteService

func (s *noteService) Create(req dtoExample.NoteCreateReq) (*exampleModel.Note, error) {
	// 只从请求复制可编辑字段，创建成功后直接返回仓储回填了主键的对象。
	n := &exampleModel.Note{Title: req.Title, Content: req.Content}
	if err := s.repo.Create(n); err != nil {
		return nil, err
	}
	return n, nil
}

func (s *noteService) Delete(id uint) error {
	return s.repo.Delete(id)
}

func (s *noteService) List() ([]exampleModel.Note, error) {
	return s.repo.List()
}
