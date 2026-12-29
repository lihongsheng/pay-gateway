package entity

import (
	"errors"
	"time"

	"github.com/lihongsheng/pay-gateway/plugin/routing/enum"
)

// Rule 分开保存编辑器条件、可执行 DSL 和 THEN 动作，条件和动作共同决定候选范围。
type Rule struct {
	Engine, EngineVersion string          // 执行引擎标识和对应版本号
	SchemaVersion         int             // 规则定义结构版本，默认 1
	ID                    int64           // 记录主键
	RuleNo                string          // 网关生成的路由规则编号
	RuleName              string          // 路由规则名称
	RuleDesc              string          // 规则用途说明
	RuleStatus            enum.RuleStatus // 路由规则启停状态
	RuleJSON              string          // 编辑器保存的 WHEN 条件树 JSON
	RuleDSL               string          // 对应引擎编译出的可执行规则
	ThenJSON              string          // 路由插件执行的 THEN 动作 JSON
	Priority              int             // 匹配优先级，数值越大越先执行
	CreateBy              int             // 创建规则的用户主键
	UpdateBy              int             // 最近编辑规则的用户主键
	Remark                string          // 内部备注
	MchNo                 string          // 商户编号，与应用编号共同限定数据范围
	AppNo                 string          // 商户下的应用编号
	CreatedAt             time.Time       // 记录创建时间
	UpdatedAt             time.Time       // 最近一次更新时间
	DeletedAt             *time.Time      // 软删除时间，为空表示未删除
}

// CheckScope 校验规则所属商户，空范围仅供已确认的平台身份使用。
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
