package router

import (
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/gin-gonic/gin"
	"mygo-immigration/backend/internal/handler"
)

func TestPolicySourcePermissions(t *testing.T) {
	manage := []string{"ai:policy", "ai:policy-publish", "ai:manage"}
	for _, tc := range []struct {
		method, path string
		permissions  []string
	}{
		{"GET", "/ai-writing/sources", []string{"ai:policy"}},
		{"POST", "/ai-writing/sources", manage},
		{"PUT", "/ai-writing/sources/5", manage},
		{"POST", "/ai-writing/sources/5/check", manage},
		{"POST", "/ai-writing/sources/5/confirm", manage},
		{"POST", "/ai-writing/sources/5/reanalyze", manage},
		{"GET", "/ai-policies/5/diagnosis", []string{"ai:policy"}},
		{"POST", "/ai-writing/knowledge/2/retry", manage},
		{"POST", "/ai-writing/knowledge/2/confirm", []string{"ai:policy", "ai:policy-publish"}},
		{"GET", "/ai-writing/knowledge", []string{"ai:policy"}},
		{"GET", "/ai-writing/knowledge/settings", manage},
		{"PUT", "/ai-writing/knowledge/settings", manage},
		{"GET", "/ai-writing/knowledge/links", []string{"ai:policy"}},
		{"GET", "/ai-writing/knowledge/research", []string{"ai:policy"}},
		{"POST", "/ai-writing/knowledge/links/4", manage},
		{"POST", "/ai-writing/knowledge/research/3/resolve", []string{"ai:policy", "ai:policy-publish"}},
		{"POST", "/ai-writing/knowledge/2/maintenance", manage},
		{"POST", "/ai-writing/knowledge/verify", []string{"ai:policy", "ai:policy-publish"}},
		{"POST", "/ai-writing/policy-drafts/extract", []string{"ai:policy"}},
		{"GET", "/ai-writing/reviews", []string{"pages:read", "ai:seo", "ai:body"}},
		{"GET", "/seo-workbench/articles", []string{"pages:read"}},
		{"GET", "/seo-workbench/articles/7/history", []string{"pages:read", "ai:seo", "ai:body"}},
		{"GET", "/seo-workbench/articles/7/history/2", []string{"pages:read", "pages:write", "ai:seo", "ai:body"}},
		{"GET", "/seo-workbench/metrics", []string{"pages:read", "ai:seo", "ai:body"}},
		{"GET", "/seo-workbench/reviews?ids=7", []string{"pages:read", "ai:seo", "ai:body"}},
		{"POST", "/ai-writing/reviews/3/confirm-seo", []string{"pages:read", "pages:write", "ai:seo", "ai:body"}},
		{"GET", "/ai-policies/5/impact", []string{"ai:policy", "pages:read"}},
	} {
		for i, missing := range tc.permissions {
			r := gin.New()
			codes := slices.Delete(slices.Clone(tc.permissions), i, i+1)
			if !slices.Contains(tc.permissions, "pages:write") {
				codes = append(codes, "pages:write")
			}
			admin := r.Group("/admin", func(c *gin.Context) {
				c.Set("user_id", uint64(1)) // 防止缺少账号本身触发的 403 掩盖路由少挂权限。
				c.Set("permissions", append(codes, "ai:publish", "ai:skills"))
			})
			registerAdminPolicyRoutes(admin, &handler.Handler{})
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(tc.method, "/admin"+tc.path, nil))
			if w.Code != 403 {
				t.Errorf("%s %s missing %s: %d", tc.method, tc.path, missing, w.Code)
			}
		}
	}
}
