package entity

import (
	"errors"
	"time"

	"github.com/lihongsheng/pay-gateway/plugin/routing/enum"
)

// Rule 分开保存编辑器条件、可执行 DSL 和 THEN 动作，条件和动作共同决定候选范围。
type Rule struct {
	Engine, EngineVersion string
	SchemaVersion         int
	ID                    int64
	RuleNo                string
	RuleName              string
	RuleDesc              string
	RuleStatus            enum.RuleStatus
	RuleJSON              string
	RuleDSL               string
	ThenJSON              string
	Priority              int
	CreateBy              int
	UpdateBy              int
	Remark                string
	MchNo                 string
	AppNo                 string
	CreatedAt             time.Time
	UpdatedAt             time.Time
	DeletedAt             *time.Time
}

func (r Rule) CheckScope(merchant string) error {
	if merchant != "" && merchant != r.MchNo {
		return errors.New("无权访问此规则")
	}
	return nil
}

// CheckEditable 编辑时即使由平台操作也要保留原商户，生效中的规则需先停用。
func (r Rule) CheckEditable(merchant string) error {
	if merchant != r.MchNo {
		return errors.New("不能变更规则所属商户")
	}
	if r.RuleStatus == enum.RuleStatusActive {
		return errors.New("激活中的规则不允许编辑")
	}
	return nil
}
