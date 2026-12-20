package router

import (
	"github.com/gin-gonic/gin"
	"mygo-immigration/backend/internal/handler"
	"net/http/httptest"
	"testing"
)

func TestPolicyPermissions(t *testing.T) {
	for _, tc := range []struct {
		method, path string
		published    bool
	}{
		{"POST", "/ai-policy-matches", false}, {"GET", "/ai-policies", false}, {"POST", "/ai-policies", false}, {"GET", "/ai-policies/1", false}, {"PUT", "/ai-policies/1/draft", false}, {"POST", "/ai-policies/1/review", false}, {"POST", "/ai-policies/1/publish", true}, {"POST", "/ai-policies/1/withdraw", true}, {"POST", "/ai-policies/1/rollback", true}, {"GET", "/ai-policies/1/versions", false}, {"GET", "/ai-policies/1/versions/1", false},
	} {
		r := gin.New()
		permission := "ai:policy-publish"
		if tc.published {
			permission = "ai:policy"
		}
		admin := r.Group("/admin", func(c *gin.Context) {
			c.Set("permissions", []string{"ai:manage", "ai:skills", "ai:publish", permission})
		})
		registerAdminPolicyRoutes(admin, &handler.Handler{})
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(tc.method, "/admin"+tc.path, nil))
		if w.Code != 403 {
			t.Errorf("%s got %d", tc.path, w.Code)
		}
	}
}
