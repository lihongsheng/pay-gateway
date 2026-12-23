package api

import (
	"github.com/gin-gonic/gin"
	"github.com/lihongsheng/pay-gateway/enum"
	"github.com/lihongsheng/pay-gateway/plugin/risk/application"
	"github.com/lihongsheng/pay-gateway/utils/jwt"
	"net/http/httptest"
	"testing"
)

func TestRiskPlatformOnly(t *testing.T) {
	h := Handler{Service: &application.Service{}}
	router := gin.New()
	router.GET("/", h.Platform, func(c *gin.Context) { c.Status(204) })
	for _, user := range []jwt.User{{ID: 1, SystemType: enum.SystemTypePlatform}, {ID: 2, SystemType: enum.SystemTypeMch, MchID: 1}, {}} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/", nil)
		router.ServeHTTP(w, req.WithContext(jwt.NewUserCtx(req.Context(), user)))
		if (w.Code == 204) != (user.ID == 1) {
			t.Fatalf("unexpected access %d: %d", user.ID, w.Code)
		}
	}
}
