// Package dto 定义示例笔记的请求参数。
package dto

// NoteCreateReq 新建笔记
type NoteCreateReq struct {
	Title   string `json:"title"`   // 笔记标题
	Content string `json:"content"` // 笔记正文
}
