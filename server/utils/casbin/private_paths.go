package casbin

import (
	"encoding/json"
	"strings"

	gormadapter "github.com/casbin/gorm-adapter/v3"
	"github.com/lihongsheng/pay-gateway/model/system"
	"gorm.io/gorm"
)

// 只迁移旧业务前缀，保留方法、路由参数及各角色原先的授权范围。
func privatePath(path string) string {
	switch {
	case path == "/api/v1/base/login", path == "/api/v1/base/captcha":
		return path
	case strings.HasPrefix(path, "/api/v1/base/"), strings.HasPrefix(path, "/api/v1/system/"):
		return "/private/v1/" + strings.TrimPrefix(path, "/api/v1/")
	case strings.HasPrefix(path, "/api/plugin/"):
		rest := strings.TrimPrefix(path, "/api/plugin/")
		// 旧插件地址 /api/plugin/<name>/v1/... 只保留一次版本号。
		if name, tail, ok := strings.Cut(rest, "/v1/"); ok && !strings.Contains(name, "/") {
			rest = name + "/" + tail
		}
		return "/private/v1/plugin/" + rest
	default:
		return path
	}
}

func migratePrivatePaths(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if tx.Migrator().HasColumn(&system.SysMenu{}, "api_rules") {
			var menus []system.SysMenu
			if err := tx.Unscoped().Select("id", "api_rules").Where("api_rules LIKE ?", "%/api/%").Find(&menus).Error; err != nil {
				return err
			}
			for _, menu := range menus {
				// 只替换 path，保留自定义规则的其他字段。
				var rules []map[string]json.RawMessage
				if json.Unmarshal([]byte(menu.ApiRules), &rules) != nil {
					continue
				}
				changed := false
				for _, rule := range rules {
					var path string
					if json.Unmarshal(rule["path"], &path) != nil {
						continue
					}
					if next := privatePath(path); next != path {
						rule["path"], _ = json.Marshal(next)
						changed = true
					}
				}
				if changed {
					data, err := json.Marshal(rules)
					if err != nil {
						return err
					}
					if err := tx.Unscoped().Model(&menu).UpdateColumn("api_rules", string(data)).Error; err != nil {
						return err
					}
				}
			}
		}

		var policies []gormadapter.CasbinRule
		if err := tx.Where("ptype = ? AND v1 LIKE ?", "p", "/api/%").Find(&policies).Error; err != nil {
			return err
		}
		for _, policy := range policies {
			next := privatePath(policy.V1)
			if next == policy.V1 {
				continue
			}
			var count int64
			if err := tx.Model(&gormadapter.CasbinRule{}).
				Where("ptype = ? AND v0 = ? AND v1 = ? AND v2 = ? AND v3 = ? AND v4 = ? AND v5 = ?",
					policy.Ptype, policy.V0, next, policy.V2, policy.V3, policy.V4, policy.V5).Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				// 部分迁移过的库中可能同时存在新旧路径，合并完全相同的策略。
				if err := tx.Delete(&policy).Error; err != nil {
					return err
				}
			} else if err := tx.Model(&policy).UpdateColumn("v1", next).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
