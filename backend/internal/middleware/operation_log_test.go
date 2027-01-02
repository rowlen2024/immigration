package middleware

import (
	"net/http/httptest"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/model"

	"github.com/gin-gonic/gin"
)

// 业务响应必须原样返回。无数据响应靠路由参数定位，登录口令、咨询人和原始 UA 不能入库。
func TestOperationLog(t *testing.T) {
	for _, tc := range []struct {
		method, route, url           string
		status                       int
		body, module, action, object string
		id                           uint64
		result                       string
	}{
		{"POST", "projects/:id/requirements", "projects/12/requirements", 201, `{"data":{"id":32,"label":"年龄"}}`, "requirements", "create", "项目 #12 · 年龄", 32, "success"},
		{"DELETE", "projects/:id/cost-items/:cid", "projects/12/cost-items/7", 200, `{}`, "cost-items", "delete", "项目 #12", 7, "success"},
		{"PUT", "projects/:id/unpublish", "projects/12/unpublish", 403, `{}`, "projects", "unpublish", "", 12, "failed"},
		{"PUT", "leads/:id", "leads/9", 200, `{"data":{"name":"private","notes":"private"}}`, "leads", "update", "", 9, "success"},
		{"POST", "media/cleanup", "media/cleanup", 200, `{"data":{"deleted":2,"failed":["private"]}}`, "media", "cleanup", "媒体 3 项", 0, "partial"},
		{"POST", "media/cleanup", "media/cleanup", 200, `{"data":{"deleted":0,"failed":["private"]}}`, "media", "cleanup", "媒体 1 项", 0, "failed"},
		{"POST", "ai-corrections/tasks/:id/save", "ai-corrections/tasks/19/save", 200, `{"data":{"page_id":6,"title":"新闻","content":"private"}}`, "pages", "correction", "新闻", 6, "success"},
		{"PUT", "ai-settings", "ai-settings", 400, `{"message":"private"}`, "ai_settings", "update", "", 0, "failed"},
		{"GET", "projects", "projects", 200, `{}`, "", "", "", 0, ""},
		{"POST", "ai-writing/tasks", "ai-writing/tasks", 200, `{}`, "", "", "", 0, ""},
		{"POST", "ai-writing/knowledge/verify", "ai-writing/knowledge/verify", 200, `{}`, "", "", "", 0, ""},
		{"POST", "ai-policies/:id/publish", "ai-policies/1/publish", 200, `{}`, "", "", "", 0, ""},
	} {
		t.Run(tc.method+tc.route, func(t *testing.T) {
			var entries []model.OperationLog
			engine := gin.New()
			engine.Use(OperationLog(func(e *model.OperationLog) { entries = append(entries, *e) }, false))
			engine.Handle(tc.method, "/api/v1/admin/"+tc.route, func(c *gin.Context) {
				c.Set("username", "tester")
				c.Set("user_id", uint64(4))
				c.Data(tc.status, "application/json", []byte(tc.body))
			})
			req := httptest.NewRequest(tc.method, "/api/v1/admin/"+tc.url, strings.NewReader("private"))
			req.Header.Set("X-Real-IP", "10.1.2.3")
			req.Header.Set("User-Agent", "Android Chrome/116.0 private")
			w := httptest.NewRecorder()
			engine.ServeHTTP(w, req)
			if w.Code != tc.status || w.Body.String() != tc.body {
				t.Fatal("响应被修改")
			}
			if tc.module == "" {
				if len(entries) != 0 {
					t.Fatal("误记录", entries)
				}
				return
			}
			if len(entries) != 1 {
				t.Fatal(entries)
			}
			e := entries[0]
			var id uint64
			if e.TargetID != nil {
				id = *e.TargetID
			}
			if e.Target != tc.module || e.Action != tc.action || id != tc.id || e.Details.Object != tc.object || e.Details.Result != tc.result ||
				e.Details.Operator != "tester" || e.IP != "192.0.2.1" || e.Details.Client != "Android / Chrome" {
				t.Fatal(e, id)
			}
		})
	}
}
