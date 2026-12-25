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
		{"state=approved", 403}, {"reasons=review,seo", 403}, {"reasons=illegal", 400}, {"state=unknown", 400}, {"issues=unknown", 400}, {"kind=all", 400}, {"page=0", 400}, {"per_page=21", 400}, {"indexable=maybe", 400},
	} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("GET", "/admin/seo-workbench/articles?"+tc.query, nil)
		c.Set("permissions", []string{"pages:read", "ai:seo"})
		(&Handler{}).WorkbenchArticles(c)
		if w.Code != tc.code {
			t.Errorf("%s: %d", tc.query, w.Code)
		}
	}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/admin/seo-workbench/articles?issues=标题重复,无异常&reasons=evidence,seo&indexable=false", nil)
	var f dto.WorkbenchFilter
	if err := c.ShouldBindQuery(&f); err != nil || len(f.Issues) != 2 || f.PerPage != 20 || f.Page != 1 || f.Indexable == nil || *f.Indexable {
		t.Fatal(f, err)
	}
}
