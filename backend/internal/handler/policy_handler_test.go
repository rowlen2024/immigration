package handler

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// TestPolicyActionPermissions 检查政策操作所需的审核和发布权限。
func TestPolicyActionPermissions(t *testing.T) {
	h := &Handler{}
	for _, tc := range []struct {
		action      string
		handler     gin.HandlerFunc
		permissions []string
		body        string
		code        int
	}{
		{"return", h.EditPolicy("review"), []string{"ai:policy"}, `{"draft_revision":1,"base_version":1,"action":"return"}`, 403},
		{"publish via review", h.EditPolicy("review"), []string{"ai:policy"}, `{"draft_revision":1,"base_version":1,"action":"publish"}`, 400},
		{"rollback via save", h.EditPolicy("draft"), []string{"ai:policy"}, `{"draft_revision":1,"base_version":1,"action":"rollback"}`, 400},
		{"duplicate source", h.CreatePolicy, []string{"ai:policy"}, `{"policy_key":"hk","draft":{"sources":[{"url":"a","url":"b"}]}}`, 400},
		{"缺少复核版本", h.ConfirmPageSEOReview, nil, `{}`, 400},
		{"空复核版本", h.ConfirmPageSEOReview, nil, `{"base_revision":""}`, 400},
		{"复核夹带更新内容", h.ConfirmPageSEOReview, nil, `{"base_revision":"old","meta_title":"改稿"}`, 400},
	} {
		t.Run(tc.action, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest("POST", "/", strings.NewReader(tc.body))
			c.Set("permissions", tc.permissions)
			c.Params = gin.Params{{Key: "id", Value: "1"}}
			tc.handler(c)
			if w.Code != tc.code {
				t.Errorf("got %d, want %d", w.Code, tc.code)
			}
		})
	}
}
