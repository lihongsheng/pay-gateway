package install

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/lihongsheng/pay-gateway/config"
	"github.com/lihongsheng/pay-gateway/core/installer"
	dto "github.com/lihongsheng/pay-gateway/dto/install"
	"github.com/lihongsheng/pay-gateway/enum"
	"github.com/lihongsheng/pay-gateway/global"
	"github.com/lihongsheng/pay-gateway/model/system"
	"golang.org/x/crypto/bcrypt"
)

func TestInstallAndReconnect(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte("db: {}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, _, err := config.Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	global.Cfg = cfg
	defer func() {
		closeGormDB(global.DB)
		global.SetDB(nil)
		global.Cfg = nil
		global.Installed.Store(false)
	}()

	svc := NewService()
	req := dto.InitReq{
		DB:    config.DB{Driver: "sqlite", Path: filepath.Join(dir, "test.db")},
		Admin: installer.AdminSeed{Username: "chosen-owner", Password: "test-password", Nickname: "原管理员"},
	}
	run := func(req dto.InitReq) error {
		_, err := svc.Install(context.Background(), req, nil)
		return err
	}
	// 空库不能通过接入流程初始化。
	req.UseExisting = true
	if run(req) == nil || global.Installed.Load() {
		t.Fatal("accepted uninstalled database")
	}
	req.UseExisting = false
	if err := run(req); err != nil {
		t.Fatal(err)
	}
	if !svc.Status().Installed {
		t.Fatal("missing installation marker")
	}
	var users int64
	if err := global.DB.Unscoped().Model(&system.SysUser{}).Count(&users).Error; err != nil || users != 1 {
		t.Fatalf("expected only the submitted platform account, got %d, err=%v", users, err)
	}
	var original system.SysUser
	if err := global.DB.First(&original, "username = ?", req.Admin.Username).Error; err != nil {
		t.Fatal(err)
	}
	if err := verifyExisting(global.DB, req.Admin); err != nil {
		t.Fatalf("submitted credentials cannot access the installed system: %v", err)
	}
	req.UseExisting = true
	if !errors.Is(run(req), ErrAlreadyInstalled) {
		t.Fatal("allowed switching a running installation")
	}

	// 校验商户身份不能用来接入已有系统。
	if err := global.DB.Model(&original).Update("system_type", enum.SystemTypeMch).Error; err != nil {
		t.Fatal(err)
	}
	if verifyExisting(global.DB, req.Admin) == nil {
		t.Fatal("accepted merchant account")
	}
	// 模拟单平台旧库和容器配置丢失。
	req.Admin.Password = "old42"
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Admin.Password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if err := global.DB.Model(&original).Update("password", string(hash)).Error; err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"sys_users", "sys_roles", "sys_menus"} {
		for _, col := range []string{"system_type", "mch_id"} {
			if table == "sys_menus" && col == "mch_id" {
				continue
			}
			if err := global.DB.Exec("ALTER TABLE " + table + " DROP COLUMN " + col).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	closeGormDB(global.DB)
	global.SetDB(nil)
	global.Installed.Store(false)
	global.Cfg.DB = config.DB{}
	if err := config.Save(global.Cfg); err != nil {
		t.Fatal(err)
	}
	check := svc.CheckDB(dto.CheckDBReq{DB: req.DB})
	if !check.Installed || !check.DBConnected {
		t.Fatalf("check: %+v", check)
	}
	req.UseExisting = false
	if run(req) == nil {
		t.Fatal("allowed reinstall")
	}
	req.UseExisting = true
	wrong := req
	wrong.Admin.Password = "wrong"
	if run(wrong) == nil || global.DB != nil || global.Cfg.DB.Configured() || global.Installed.Load() {
		t.Fatal("failed verification must leave server unconfigured")
	}
	req.Admin.Nickname = "不要覆盖"
	if err := run(req); err != nil {
		t.Fatal(err)
	}
	saved, _, err := config.Load(cfgPath)
	if err != nil || saved.DB.Path != req.DB.Path || !svc.Status().Installed || !global.Installed.Load() {
		t.Fatal("connection was not persisted", err)
	}
	var user system.SysUser
	if err := global.DB.First(&user, "username = ? AND system_type = ? AND mch_id = 0", req.Admin.Username, enum.SystemTypePlatform).Error; err != nil {
		t.Fatal(err)
	}
	if user.ID != original.ID || user.Nickname != original.Nickname || user.Password != string(hash) {
		t.Fatal("admin changed")
	}
	var count int64
	if err := global.DB.Model(&system.SysInstall{}).Count(&count).Error; err != nil || count != 1 {
		t.Fatal("installation marker changed", err)
	}
}
