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
		{"POST", "/seo-workbench/drafts", []string{"ai:seo"}},
		{"GET", "/ai-settings", []string{"ai:manage"}},
		{"PUT", "/ai-settings", []string{"ai:manage"}},
		{"POST", "/ai-settings/test", []string{"ai:manage"}},
		{"GET", "/ai-writing/pages/3/revision", []string{"pages:read", "pages:write", "ai:seo"}},
		{"POST", "/ai-corrections/batches", []string{"pages:read", "pages:write", "ai:seo", "ai:body"}},
		{"POST", "/ai-corrections/statuses", []string{"pages:read", "pages:write", "ai:seo", "ai:body"}},
		{"GET", "/ai-corrections/active", []string{"pages:read", "pages:write", "ai:seo", "ai:body"}},
		{"POST", "/ai-corrections/pages/3", []string{"pages:read", "pages:write", "ai:seo", "ai:body"}},
		{"POST", "/ai-corrections/tasks/3/cancel", []string{"pages:read", "pages:write", "ai:seo", "ai:body"}},
		{"POST", "/ai-corrections/tasks/3/retry", []string{"pages:read", "pages:write", "ai:seo", "ai:body"}},
		{"POST", "/ai-corrections/tasks/3/draft", []string{"pages:read", "pages:write", "ai:seo", "ai:body"}},
		{"POST", "/ai-corrections/tasks/3/save", []string{"pages:read", "pages:write", "ai:seo", "ai:body"}},
		{"POST", "/ai-corrections/findings/3/decision", []string{"pages:read", "pages:write", "ai:seo", "ai:body"}},
		{"GET", "/ai-corrections/tasks", []string{"pages:read", "pages:write", "ai:seo", "ai:body"}},
		{"GET", "/ai-corrections/tasks/3", []string{"pages:read", "pages:write", "ai:seo", "ai:body"}},
		{"GET", "/ai-corrections/tasks/3/page", []string{"pages:read", "pages:write", "ai:seo", "ai:body"}},
		{"GET", "/ai-corrections/pages/3/report", []string{"pages:read", "pages:write", "ai:seo", "ai:body"}},
		{"GET", "/ai-corrections/pages/3/history", []string{"pages:read", "pages:write", "ai:seo", "ai:body"}},
		{"POST", "/ai-writing/tasks", []string{"ai:seo"}},
		{"GET", "/ai-writing/tasks/demo", []string{"ai:seo"}},
		{"POST", "/ai-writing/tasks/demo/step", []string{"ai:seo"}},
		{"POST", "/ai-writing/tasks/demo/cancel", []string{"ai:seo"}},
		{"POST", "/ai-writing/tasks/demo/verify", []string{"ai:seo"}},

		{"GET", "/ai-writing/skills", []string{"ai:skills"}},
		{
			"GET",
			"/ai-writing/skills/policy-correction/articles",
			[]string{"ai:skills", "pages:read", "pages:write", "ai:seo", "ai:body"},
		},
		{
			"GET",
			"/ai-writing/skills/policy-correction/articles/3/revision",
			[]string{"ai:skills", "pages:read", "pages:write", "ai:seo", "ai:body"},
		},
		{
			"POST",
			"/ai-writing/skills/policy-correction/test",
			[]string{"ai:skills", "pages:read", "pages:write", "ai:seo", "ai:body"},
		},
		{"GET", "/ai-writing/skills/writing-seo", []string{"ai:skills"}},
		{"GET", "/ai-writing/skills/writing-seo/versions", []string{"ai:skills"}},
		{"GET", "/ai-writing/skills/writing-seo/versions/1", []string{"ai:skills"}},
		{"PUT", "/ai-writing/skills/writing-seo/draft", []string{"ai:skills"}},
		{"POST", "/ai-writing/skills/writing-seo/test", []string{"ai:skills"}},
		{"POST", "/ai-writing/skills/writing-seo/publish", []string{"ai:skills", "ai:publish"}},
		{"POST", "/ai-writing/skills/writing-seo/rollback", []string{"ai:skills", "ai:publish"}},

		{"POST", "/project-categories/seo-context", []string{"projects:read", "projects:write", "ai:seo"}},
	} {
		for _, missing := range tc.required {
			var codes []string
			for _, code := range []string{"settings:write", "ai:manage", "ai:skills", "ai:publish", "ai:seo", "ai:body", "pages:read", "pages:write", "projects:write", "projects:read"} {
				if code != missing {
					codes = append(codes, code)
				}
			}
			r := gin.New()
			h := &handler.Handler{}
			admin := r.Group("/admin", func(c *gin.Context) { c.Set("user_id", uint64(1)); c.Set("permissions", codes) })
			registerAdminAIRoutes(admin, h)
			registerWritingRoutes(admin, h)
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
