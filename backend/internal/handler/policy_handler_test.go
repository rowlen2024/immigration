package handler

import (
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"mygo-immigration/backend/internal/dto"
)

// TestPolicyReviewFilters 复查编号沿用工作台批次约定；缺省筛选仍允许查询整个清单。
func TestPolicyReviewFilters(t *testing.T) {
	h := &Handler{}
	for _, query := range []string{"ids=", "ids=0", "ids=3,a", "ids=-5", "ids=5,,8", "ids=1" + strings.Repeat(",2", 20), "published=abc"} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("GET", "/admin/ai-writing/reviews?"+query, nil)
		h.PolicyReviews(c)
		if w.Code != 400 {
			t.Fatalf("无效条件 %q 应在查询前返回 400，收到 %d", query, w.Code)
		}
	}
	for _, query := range []string{"", "ids=5,8,2&published=true&status=review"} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("GET", "/admin/ai-writing/reviews?"+query, nil)
		var filter dto.PolicyReviewFilter
		if err := c.ShouldBindQuery(&filter); err != nil {
			t.Fatal(err)
		}
		if query == "" {
			if len(filter.IDs) != 0 || filter.Published || filter.Status != "" {
				t.Fatal("省略筛选改变了查询范围", filter)
			}
		} else if !slices.Equal(filter.IDs, []uint64{5, 8, 2}) || !filter.Published || filter.Status != "review" {
			t.Fatal("查询未保留筛选条件", filter)
		}
	}
}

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
