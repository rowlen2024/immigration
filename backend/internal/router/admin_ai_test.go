package router

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"mygo-immigration/backend/internal/handler"
)

// For each route remove one permission at a time. An empty handler would panic
// if any partial permission set could reach the database or model client.
func TestAdminAIRoutePermissions(t *testing.T) {
	for _, tc := range []struct {
		method, path string
		required     []string
	}{
		{"GET", "/ai-settings", []string{"ai:manage"}},
		{"PUT", "/ai-settings", []string{"ai:manage"}},
		{"POST", "/ai-settings/test", []string{"ai:manage"}},
		{"GET", "/ai-skills", []string{"ai:skills"}},
		{"GET", "/ai-skills/seo-news", []string{"ai:skills"}},
		{"GET", "/ai-skills/seo-news/versions", []string{"ai:skills"}},
		{"GET", "/ai-skills/seo-news/versions/1", []string{"ai:skills"}},
		{"PUT", "/ai-skills/seo-news/draft", []string{"ai:skills"}},
		{"POST", "/ai-skills/seo-news/test", []string{"ai:skills"}},
		{"POST", "/ai-skills/seo-news/publish", []string{"ai:skills", "ai:publish"}},
		{"POST", "/ai-skills/seo-news/rollback", []string{"ai:skills", "ai:publish"}},
		{"POST", "/pages/seo-suggestions", []string{"pages:write", "ai:seo"}},
		{"POST", "/project-categories/seo-suggestions", []string{"projects:write", "ai:seo"}},
	} {
		for _, missing := range tc.required {
			var codes []string
			for _, code := range []string{"settings:write", "ai:manage", "ai:skills", "ai:publish", "ai:seo", "pages:write", "projects:write"} {
				if code != missing {
					codes = append(codes, code)
				}
			}
			r := gin.New()
			h := &handler.Handler{}
			admin := r.Group("/admin", func(c *gin.Context) { c.Set("user_id", uint64(1)); c.Set("permissions", codes) })
			registerAdminAIRoutes(admin, h)
			registerAdminPageRoutes(admin, h)
			registerAdminProjectRoutes(admin, h)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(tc.method, "/admin"+tc.path, nil))
			if w.Code != 403 {
				t.Errorf("%s without %s: %d", tc.path, missing, w.Code)
			}
		}
	}
}
