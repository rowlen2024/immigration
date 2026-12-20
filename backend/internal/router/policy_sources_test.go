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
		{"POST", "/ai-writing/policy-drafts/extract", []string{"ai:policy"}},
		{"GET", "/ai-writing/reviews", []string{"pages:read", "ai:seo", "ai:body"}},
		{"GET", "/ai-policies/5/impact", []string{"ai:policy", "pages:read"}},
	} {
		for i, missing := range tc.permissions {
			r := gin.New()
			codes := slices.Delete(slices.Clone(tc.permissions), i, i+1)
			admin := r.Group("/admin", func(c *gin.Context) { c.Set("permissions", append(codes, "ai:publish", "pages:write", "ai:skills")) })
			registerAdminPolicyRoutes(admin, &handler.Handler{})
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(tc.method, "/admin"+tc.path, nil))
			if w.Code != 403 {
				t.Errorf("%s %s missing %s: %d", tc.method, tc.path, missing, w.Code)
			}
		}
	}
}
