package router

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"mygo-immigration/backend/internal/handler"

	"github.com/gin-gonic/gin"
)

func TestAdminProjectActionPermissions(t *testing.T) {
	// 使用非法 ID 让有权请求在处理器的参数校验处返回 400，无需连接数据库。
	const links = "/admin/pages/bad/projects"
	const pageStatus = "/admin/pages/bad/status"
	// auditSources 使用无效编号，确认有读取权限的请求会进入处理器。
	const auditSources = "/admin/pages/audit-sources?ids=bad"
	const unpublish = "/admin/projects/bad/unpublish"
	for _, tc := range []struct {
		method, path string
		permissions  []string
		want         int
	}{
		{http.MethodPut, unpublish, []string{"projects:read", "pages:write"}, http.StatusForbidden},
		{http.MethodPut, unpublish, []string{"projects:write"}, http.StatusBadRequest},
		{http.MethodPut, pageStatus, []string{"pages:read", "projects:write"}, http.StatusForbidden},
		{http.MethodPut, pageStatus, []string{"pages:write"}, http.StatusBadRequest},
		{http.MethodGet, auditSources, []string{"pages:write"}, http.StatusForbidden},
		{http.MethodGet, auditSources, []string{"pages:read"}, http.StatusBadRequest},
		{http.MethodGet, links, []string{"pages:read"}, http.StatusForbidden},
		{http.MethodGet, links, []string{"projects:read"}, http.StatusForbidden},
		{http.MethodGet, links, []string{"projects:read", "pages:read"}, http.StatusBadRequest},
		{http.MethodPost, links, []string{"pages:write"}, http.StatusForbidden},
		{http.MethodPost, links, []string{"projects:read", "pages:read"}, http.StatusForbidden},
		{http.MethodPost, links, []string{"projects:read", "pages:write"}, http.StatusBadRequest},
	} {
		r := gin.New()
		admin := r.Group("/admin", func(c *gin.Context) { c.Set("permissions", tc.permissions) })
		h := &handler.Handler{}
		registerAdminProjectRoutes(admin, h)
		registerAdminPageRoutes(admin, h)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != tc.want {
			t.Errorf("%s %s %v: got %d, want %d", tc.method, tc.path, tc.permissions, w.Code, tc.want)
		}
	}
}
