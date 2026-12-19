package install

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	dto "github.com/lihongsheng/pay-gateway/dto/install"
)

func TestBindInitAdmin(t *testing.T) {
	for _, tc := range []struct {
		name               string
		existing           bool
		username, password string
		wantError          string
	}{
		{"legacy password", true, "admin", "old42", ""},
		{"legacy name", true, "ab", "old42", ""},
		{"empty password", true, "admin", "", "请输入"},
		{"empty username", true, "", "old42", "请输入"},
		{"blank username", false, "   ", "abcdef", "请输入"},
		{"blank password", false, "abc", "      ", "密码不能全为空格"},
		{"new short password", false, "admin", "old42", "6 到 64"},
		{"new short name", false, "ab", "abcdef", "3 到 32"},
		{"new valid", false, "abc", "abcdef", ""},
		{"new long password", false, "abc", strings.Repeat("a", 65), "6 到 64"},
		{"bcrypt byte limit", false, "abc", strings.Repeat("字", 25), "72 字节"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body, err := json.Marshal(gin.H{
				"use_existing": tc.existing, "db": gin.H{"driver": "sqlite"},
				"admin": gin.H{"username": tc.username, "password": tc.password},
			})
			if err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/install/init", bytes.NewReader(body))
			var req dto.InitReq
			ok := bindInit(c, &req)
			if ok != (tc.wantError == "") || !strings.Contains(rec.Body.String(), tc.wantError) {
				t.Fatalf("accepted=%t, response=%s", ok, rec.Body.String())
			}
		})
	}
}
