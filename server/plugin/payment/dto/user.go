package dto

import (
	"errors"
	"github.com/lihongsheng/pay-gateway/enum"
)

// User 当前登录用户信息（从 JWT 解析）
type User struct {
	UserID    int64           `json:"user_id"`     // 当前登录用户主键
	UserType  enum.SystemType `json:"user_type"`   // 登录身份所属系统类型，区分平台和商户
	HaveMchNo string          `json:"have_mch_no"` // 当前登录身份关联的商户编号
}

// ISMch 是否为商户用户
func (u User) ISMch() bool {
	return u.UserType == enum.SystemTypeMch
}

// ISPlatform 是否为平台用户
func (u User) ISPlatform() bool {
	return u.UserType == enum.SystemTypePlatform
}

// Validate 确保商户身份携带有效的商户编号。
func (u User) Validate() error {
	if u.ISMch() {
		if u.HaveMchNo == "" {
			return errors.New("商户用户必须指定商户ID")
		}
	}
	return nil
}

// ISHaveMchID 平台用户直接通过，商户用户必须匹配目标商户编号。
func (u User) ISHaveMchID(mchNo string) error {
	if u.ISPlatform() {
		return nil
	}
	if u.HaveMchNo != mchNo {
		return errors.New("商户用户没有此商户权限")
	}
	return nil
}

// ISHaveMchIDs 平台用户直接通过，商户用户须在给定列表中找到自身编号。
func (u User) ISHaveMchIDs(mchNos []string) error {
	if u.ISPlatform() {
		return nil
	}
	for _, id := range mchNos {
		if id == u.HaveMchNo {
			return nil
		}
	}
	return errors.New("商户用户没有此商户权限")
}
