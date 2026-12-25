package router

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/lihongsheng/pay-gateway/config"
	"github.com/lihongsheng/pay-gateway/global"
	"github.com/lihongsheng/pay-gateway/model/system"
	_ "github.com/lihongsheng/pay-gateway/plugin/cashier"
	_ "github.com/lihongsheng/pay-gateway/plugin/example"
	_ "github.com/lihongsheng/pay-gateway/plugin/payment"
	_ "github.com/lihongsheng/pay-gateway/plugin/risk"
	_ "github.com/lihongsheng/pay-gateway/plugin/routing"
	serviceBase "github.com/lihongsheng/pay-gateway/service/base"
	"github.com/lihongsheng/pay-gateway/utils/casbin"
	"github.com/lihongsheng/pay-gateway/utils/jwt"
	"github.com/lihongsheng/pay-gateway/utils/response"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type activeUserService struct{ serviceBase.Service }

func (activeUserService) GetActiveUser(uint) (*system.SysUser, error) {
	return &system.SysUser{Status: 1}, nil
}

func TestPrivateRoutes(t *testing.T) {
	prevCfg, prevBase, installed := global.Cfg, serviceBase.Default, global.Installed.Load()
	t.Cleanup(func() {
		global.Cfg, serviceBase.Default = prevCfg, prevBase
		global.Installed.Store(installed)
	})
	global.Cfg = &config.Config{}
	global.Cfg.JWT.Secret = "test-only"
	global.Cfg.JWT.Expire = 60
	serviceBase.Default = activeUserService{}
	global.Installed.Store(true)
	r := gin.New()
	BusinessRouter(r)
	check := func(method, path, token string, want int) {
		t.Helper()
		req := httptest.NewRequest(method, path, nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		var res response.Body
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil || res.Code != want {
			t.Errorf("%s %s: want code %d, got %s", method, path, want, w.Body.String())
		}
	}
	checkoutRoutes := map[string]bool{"GET /public/v1/cashier/session": true, "GET /public/v1/cashier/redirect": true, "GET /public/v1/cashier/query": true, "POST /public/v1/cashier/payment": true}
	public := map[string]bool{"GET /api/v1/base/captcha": true, "POST /api/v1/base/login": true}
	for _, route := range r.Routes() {
		key := route.Method + " " + route.Path
		if strings.HasPrefix(route.Path, "/public/v1/") {
			delete(checkoutRoutes, key)
			continue
		}
		if public[key] {
			delete(public, key)
			continue
		}
		if !strings.HasPrefix(route.Path, "/private/v1/") {
			t.Errorf("business route outside private group: %s", key)
			continue
		}
		check(route.Method, route.Path, "", response.CodeUnauthorized)
	}
	for _, path := range []string{"/public/v1/payment/pay", "/public/v1/cashier/create", "/public/v1/refund"} {
		// 未携带应用编号时应由支付验签中间件拒绝，不能落入后台登录流程。
		check("POST", path, "", 400)
	}
	if len(checkoutRoutes) != 0 {
		t.Fatalf("missing checkout routes: %v", checkoutRoutes)
	}
	if len(public) != 0 {
		t.Fatalf("missing public routes: %v", public)
	}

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
	if err := casbin.Setup(db); err != nil {
		t.Fatal(err)
	}
	token, err := jwt.Sign(jwt.User{ID: 1, Role: []int64{7}}, global.Cfg.JWT)
	if err != nil {
		t.Fatal(err)
	}
	check("POST", "/private/v1/base/logout", token, response.CodeOK)
	check("GET", "/private/v1/system/user/list", token, response.CodeForbidden)
	check("GET", "/private/v1/plugin/example/note/list", token, response.CodeForbidden)
	check("GET", "/private/v1/plugin/payment/trade/search", token, response.CodeForbidden)
	check("GET", "/private/v1/plugin/routing/rule/search", token, response.CodeForbidden)
	const path = "/private/v1/plugin/list"
	check("GET", path, token, response.CodeForbidden)
	if _, err := casbin.AddPolicy(7, path, "GET"); err != nil {
		t.Fatal(err)
	}
	check("GET", path, token, response.CodeOK)
	global.Installed.Store(false)
	check("GET", path, token, response.CodeNotInstalled)
}
