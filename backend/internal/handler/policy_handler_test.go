package handler

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestPolicyActionAndScenePermissions(t *testing.T) {
	h := &Handler{}
	for _, tc := range []struct {
		action      string
		handler     gin.HandlerFunc
		permissions []string
		body        string
		code        int
	}{
		{"page", h.PolicyMatches, []string{"ai:seo", "projects:write"}, `{"scene":"seo-page","text":"文案"}`, 403},
		{"news", h.PolicyMatches, []string{"ai:seo", "projects:write"}, `{"scene":"seo-news","text":"文案"}`, 403},
		{"body", h.PolicyMatches, []string{"ai:seo", "pages:write"}, `{"scene":"body","text":"文案"}`, 403},
		{"category", h.PolicyMatches, []string{"ai:seo", "pages:write"}, `{"scene":"seo-category","text":"文案"}`, 403},
		{"return", h.EditPolicy("review"), []string{"ai:policy"}, `{"draft_revision":1,"base_version":1,"action":"return"}`, 403},
		{"publish via review", h.EditPolicy("review"), []string{"ai:policy"}, `{"draft_revision":1,"base_version":1,"action":"publish"}`, 400},
		{"rollback via save", h.EditPolicy("draft"), []string{"ai:policy"}, `{"draft_revision":1,"base_version":1,"action":"rollback"}`, 400},
		{"unknown scope", h.PolicyMatches, []string{"ai:seo", "pages:write"}, `{"scene":"seo-page","text":"文案","policy_id":1}`, 400},
		{"duplicate source", h.CreatePolicy, []string{"ai:policy"}, `{"policy_key":"hk","draft":{"sources":[{"url":"a","url":"b"}]}}`, 400},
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
