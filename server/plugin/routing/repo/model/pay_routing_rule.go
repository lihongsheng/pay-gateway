package model

import (
	"time"

	"github.com/lihongsheng/pay-gateway/plugin/routing/enum"
)

const TableNamePayRoutingRule = "pay_routing_rule"

// PayRoutingRule 路由规则
type PayRoutingRule struct {
	Engine        string          `gorm:"size:24;not null;default:builtin"`
	EngineVersion string          `gorm:"size:16;not null;default:v1"`
	SchemaVersion int             `gorm:"not null;default:1"`
	ID            int64           `gorm:"column:id;primaryKey;autoIncrement:true" json:"id"`
	RuleNo        string          `gorm:"column:rule_no;index:idx_route_active,priority:6;type:varchar(32);not null;uniqueIndex;comment:规则编号" json:"rule_no"`   // 规则编号
	RuleName      string          `gorm:"column:rule_name;type:varchar(128);not null;comment:规则名称" json:"rule_name"`                                            // 规则名称
	RuleDesc      string          `gorm:"column:rule_desc;type:text;comment:规则描述" json:"rule_desc"`                                                             // 规则描述
	RuleStatus    enum.RuleStatus `gorm:"column:rule_status;index:idx_route_active,priority:3;type:int;not null;default:1;comment:1未激活 2激活" json:"rule_status"` // 规则状态

	RuleJSON  string     `gorm:"column:rule_json;type:json;not null;comment:嵌套规则JSON（QueryBuilder格式）" json:"rule_json"` // 嵌套规则JSON
	RuleDSL   string     `gorm:"column:rule_dsl;type:text;not null;comment:引擎执行规则" json:"-"`
	ThenJSON  string     `gorm:"column:then_action;type:json;not null;comment:THEN 执行动作" json:"then_action"`                                         // 执行动作
	Priority  int        `gorm:"column:priority;index:idx_route_active,priority:5,sort:desc;type:int unsigned;not null;default:100" json:"priority"` // 优先级
	CreateBy  int        `gorm:"column:create_by;type:int unsigned;not null;default:0;comment:创建人" json:"create_by"`                                 // 创建人
	UpdateBy  int        `gorm:"column:update_by;type:int unsigned;not null;default:0;comment:更新人" json:"update_by"`                                 // 更新人
	Remark    string     `gorm:"column:remark;type:varchar(500);comment:备注" json:"remark"`                                                           // 备注
	MchNo     string     `gorm:"column:mch_no;type:varchar(100);not null;index:idx_route_active,priority:1;comment:商户编号" json:"mch_no"`              // 商户编号
	AppNo     string     `gorm:"column:app_no;type:varchar(100);index:idx_route_active,priority:2;not null;comment:应用编号" json:"app_no"`              // 应用编号
	CreatedAt time.Time  `gorm:"column:created_at;type:datetime;not null;default:CURRENT_TIMESTAMP;comment:创建时间" json:"created_at"`                  // 创建时间
	UpdatedAt time.Time  `gorm:"column:updated_at;type:datetime;not null;default:CURRENT_TIMESTAMP;comment:更新时间" json:"updated_at"`                  // 更新时间
	DeletedAt *time.Time `gorm:"column:deleted_at;index:idx_route_active,priority:4;type:datetime;index;comment:删除时间" json:"deleted_at"`             // 删除时间
}

// TableName PayRoutingRule's table name
func (*PayRoutingRule) TableName() string {
	return TableNamePayRoutingRule
}
