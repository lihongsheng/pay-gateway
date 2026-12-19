package casbin

import (
	"strings"
	"testing"

	"github.com/lihongsheng/pay-gateway/model/system"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestMigratePrivatePaths(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	defer sqlDB.Close()
	if err := db.AutoMigrate(&system.SysMenu{}); err != nil {
		t.Fatal(err)
	}
	if err := Setup(db); err != nil {
		t.Fatal(err)
	}
	menu := system.SysMenu{ApiRules: `[{"path":"/api/v1/system/user/:id","method":"DELETE","extra":1},{"path":"/api/plugin/example/v1/note/list","method":"GET"}]`}
	if err := db.Create(&menu).Error; err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/plugin/list", "/private/v1/plugin/list", "/api/plugin/example/v1/note/list"} {
		if _, err := AddPolicy(1, path, "GET"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := AddPolicy(2, "/api/v1/system/user/:id", "DELETE"); err != nil {
		t.Fatal(err)
	}
	if _, err := AddPolicy(3, "/api/plugin/payment/trade/search", "GET"); err != nil {
		t.Fatal(err)
	}
	if _, err := AddPolicy(4, "/api/plugin/routing/rule/status", "POST"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := Setup(db); err != nil {
			t.Fatal(err)
		}
		var got system.SysMenu
		if err := db.First(&got, menu.ID).Error; err != nil {
			t.Fatal(err)
		}
		for _, part := range []string{"/private/v1/system/user/:id", "/private/v1/plugin/example/note/list", `"extra":1`} {
			if !strings.Contains(got.ApiRules, part) {
				t.Errorf("missing %s in %s", part, got.ApiRules)
			}
		}
		if len(GetRolePolicies(1)) != 2 || len(GetRolePolicies(2)) != 1 {
			t.Fatal("unexpected policy count")
		}
		for _, tc := range []struct {
			role         uint
			path, method string
			want         bool
		}{
			{1, "/private/v1/plugin/list", "GET", true},
			{1, "/private/v1/plugin/example/note/list", "GET", true},
			{2, "/private/v1/plugin/example/note/list", "GET", false},
			{2, "/private/v1/system/user/12", "DELETE", true},
			{2, "/private/v1/system/user/12", "PUT", false},
			{1, "/api/plugin/list", "GET", false},
			{3, "/private/v1/plugin/payment/trade/search", "GET", true},
			{3, "/private/v1/plugin/routing/rule/status", "POST", false},
			{4, "/private/v1/plugin/routing/rule/status", "POST", true},
			{4, "/private/v1/plugin/payment/trade/search", "GET", false},
		} {
			if ok, err := Enforce(tc.role, tc.path, tc.method); err != nil || ok != tc.want {
				t.Errorf("%+v: got %v %v", tc, ok, err)
			}
		}
	}
}
