package dto

// Toggle 按策略版本切换风控启用状态的请求。
type Toggle struct {
	ID      uint  `json:"id" binding:"required"`      // 要启停的策略主键
	Version uint  `json:"version" binding:"required"` // 策略版本，写入时用于检测并发修改
	Enabled *bool `json:"enabled" binding:"required"` // 目标启停状态，显式传 false 表示停用
}

// Review 人工复核提交的结论，操作人由登录身份确定。
type Review struct {
	ID     uint   `json:"id" binding:"required"`                             // 待人工复核的记录主键
	Status string `json:"status" binding:"required,oneof=approved rejected"` // 复核结论，approved 批准或 rejected 驳回
}
