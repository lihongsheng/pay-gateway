// Package install install 模块 DTO
package install

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/lihongsheng/pay-gateway/config"
	"github.com/lihongsheng/pay-gateway/core/installer"
)

// CheckDBReq 数据库连接检测
type CheckDBReq struct {
	config.DB
	CreateIfMissing bool `json:"create_if_missing"`
}

// CheckDBResp 数据库检测响应
type CheckDBResp struct {
	Configured  bool   `json:"configured"`
	DBConnected bool   `json:"db_connected"`
	Installed   bool   `json:"installed"`
	Version     string `json:"version,omitempty"`
	Driver      string `json:"driver"`
	Reason      string `json:"reason,omitempty"`
	Created     bool   `json:"created"`
}

// InitReq 安装请求（同步 / SSE 公用）
type InitReq struct {
	Services    *Services           `json:"services,omitempty"` // 旧客户端省略时保留部署配置
	UseExisting bool                `json:"use_existing"`       // 仅接入已安装的库，Admin 用于验证原平台超级管理员
	DB          config.DB           `json:"db"    binding:"required"`
	Admin       installer.AdminSeed `json:"admin"`
}

// ValidateAdmin 接入已有系统与登录一样，提交原凭据，不套用新账号的长度规则。
func (r InitReq) ValidateAdmin() error {
	if strings.TrimSpace(r.Admin.Username) == "" || r.Admin.Password == "" {
		return errors.New("请输入管理员用户名和密码")
	}
	if r.UseExisting {
		return nil
	}
	if strings.TrimSpace(r.Admin.Username) != r.Admin.Username || strings.TrimSpace(r.Admin.Password) == "" {
		return errors.New("新账号首尾不能有空格，密码不能全为空格")
	}
	if n := utf8.RuneCountInString(r.Admin.Username); n < 3 || n > 32 {
		return errors.New("新管理员用户名长度应为 3 到 32 个字符")
	}
	if n := utf8.RuneCountInString(r.Admin.Password); n < 6 || n > 64 || len(r.Admin.Password) > 72 {
		return errors.New("新管理员密码长度应为 6 到 64 个字符，且不能超过 72 字节")
	}
	return nil
}

// InitResp 安装结果
type InitResp struct {
	OK        bool             `json:"ok"`
	CreatedDB bool             `json:"created_db"`
	Steps     []installer.Step `json:"steps"`
	Error     string           `json:"error,omitempty"`
}
