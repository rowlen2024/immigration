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
		{"GET", "/ai-writing/pages/3/revision", []string{"pages:read", "pages:write", "ai:seo"}},
		{"POST", "/ai-corrections/batches", []string{"pages:read", "pages:write", "ai:seo", "ai:body"}},
		{"POST", "/ai-corrections/statuses", []string{"pages:read", "pages:write", "ai:seo", "ai:body"}},
		{"POST", "/ai-corrections/pages/3", []string{"pages:read", "pages:write", "ai:seo", "ai:body"}},
		{"POST", "/ai-corrections/tasks/3/cancel", []string{"pages:read", "pages:write", "ai:seo", "ai:body"}},
		{"POST", "/ai-corrections/tasks/3/retry", []string{"pages:read", "pages:write", "ai:seo", "ai:body"}},
		{"POST", "/ai-corrections/tasks/3/draft", []string{"pages:read", "pages:write", "ai:seo", "ai:body"}},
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
		{"GET", "/ai-writing/skills/writing-review", []string{"ai:skills"}},
		{"GET", "/ai-writing/skills/writing-review/versions", []string{"ai:skills"}},
		{"GET", "/ai-writing/skills/writing-review/versions/1", []string{"ai:skills"}},
		{"PUT", "/ai-writing/skills/writing-review/draft", []string{"ai:skills"}},
		{"POST", "/ai-writing/skills/writing-review/test", []string{"ai:skills"}},
		{"POST", "/ai-writing/skills/writing-review/publish", []string{"ai:skills", "ai:publish"}},
		{"POST", "/ai-writing/skills/writing-review/rollback", []string{"ai:skills", "ai:publish"}},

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

func TestRetiredAIRoutes(t *testing.T) {
	r := gin.New()
	admin := r.Group("/admin")
	h := &handler.Handler{}
	registerAdminAIRoutes(admin, h)
	registerAdminPageRoutes(admin, h)
	registerAdminProjectRoutes(admin, h)
	registerAdminPolicyRoutes(admin, h)
	registerWritingRoutes(admin, h)
	for _, tc := range []struct{ method, path string }{
		{"POST", "/ai-writing/pages/3/original-review"}, {"POST", "/ai-writing/tasks/demo/record-review"},
		{"GET", "/seo-workbench/metrics"},
		{"GET", "/seo-workbench/reviews"},
		{"GET", "/seo-workbench/articles/7/history"},
		{"GET", "/seo-workbench/articles/7/history/2"},
		{"GET", "/pages/audit-sources?ids=1"},
		{"GET", "/ai-writing/reviews"},
		{"POST", "/ai-writing/reviews/3/confirm-seo"},
		{"GET", "/ai-writing/tasks/demo/review-progress"},
		{"POST", "/ai-writing/tasks/demo/parts"},
		{"GET", "/ai-skills"}, {"GET", "/ai-skills/seo-common"},
		{"GET", "/ai-skills/seo-page/versions"}, {"GET", "/ai-skills/seo-page/versions/1"},
		{"PUT", "/ai-skills/seo-news/draft"}, {"POST", "/ai-skills/seo-news/test"},
		{"POST", "/ai-skills/seo-news/publish"}, {"POST", "/ai-skills/seo-news/rollback"},
		{"POST", "/pages/seo-suggestions"}, {"POST", "/pages/body-suggestions"},
		{"POST", "/project-categories/seo-suggestions"},
		{"POST", "/pages/fact-matches"},
		{"POST", "/ai-policy-matches"},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(tc.method, "/admin"+tc.path, nil))
		if w.Code != 404 {
			t.Errorf("%s %s returned %d", tc.method, tc.path, w.Code)
		}
	}
}
