package handler

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"mygo-immigration/backend/internal/dto"
)

func TestWorkbenchFilters(t *testing.T) {
	for _, tc := range []struct {
		query string
		code  int
	}{
		{"issues=unknown", 400}, {"kind=all", 400}, {"page=0", 400}, {"per_page=21", 400}, {"indexable=maybe", 400},
	} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("GET", "/admin/seo-workbench/check?"+tc.query, nil)
		c.Set("permissions", []string{"pages:read", "ai:seo"})
		(&Handler{}).WorkbenchCheck(c)
		if w.Code != tc.code {
			t.Errorf("%s: %d", tc.query, w.Code)
		}
	}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/admin/seo-workbench/check?issues=标题重复,无异常&indexable=false", nil)
	var f dto.WorkbenchCheckFilter
	if err := c.ShouldBindQuery(&f); err != nil || len(f.Issues) != 2 || f.PerPage != 20 || f.Page != 1 || f.Indexable != "false" {
		t.Fatal(f, err)
	}
}
