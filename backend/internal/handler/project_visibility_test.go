package handler

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service"

	"github.com/gin-gonic/gin"
)

func TestPublicProjectListForcesPublishedBeforePagination(t *testing.T) {
	for _, tc := range []struct {
		query string
		admin bool
		want  string
	}{
		{"", false, "1"},
		{"?status=0", false, "1"},
		{"?status=0&status=1&page=1&per_page=5", false, "1"},
		{"?status=unrecognized", false, "1"},
		{"?status=0", true, "0"},
		{"", true, ""},
	} {
		called := false
		repo := &handlerMockProjectRepo{findAll: func(filter repository.ProjectFilter) ([]model.Project, int64, error) {
			called = true
			if filter.Status != tc.want {
				t.Errorf("admin=%t query=%q: status=%q, want %q", tc.admin, tc.query, filter.Status, tc.want)
			}
			return nil, 0, nil
		}}
		h := &Handler{svc: &service.Service{Project: testProjectService(t, repo)}}
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		if tc.admin {
			c.Request = makeGetRequest("/api/v1/admin/projects" + tc.query)
			h.AdminListProjects(c)
		} else {
			c.Request = makeGetRequest("/api/v1/projects" + tc.query)
			h.ListProjects(c)
		}
		if !called || w.Code != http.StatusOK {
			t.Fatalf("admin=%t query=%q: %d %s", tc.admin, tc.query, w.Code, w.Body.String())
		}
	}
}

// TestProjectOptionFilters 验证按路径定位、后台编号回显和搜索分页的参数传递。
func TestProjectOptionFilters(t *testing.T) {
	var filters []repository.ProjectFilter
	repo := &handlerMockProjectRepo{
		findOptions: func(filter repository.ProjectFilter) ([]repository.ProjectOptionRow, int64, error) {
			filters = append(filters, filter)
			return nil, 0, nil
		},
	}
	h := &Handler{svc: &service.Service{Project: testProjectService(t, repo)}}
	r := gin.New()
	r.GET("/projects/options", h.ListProjectOptions)
	r.GET("/admin/projects/options", h.AdminListProjectOptions)
	for _, path := range []string{
		"/projects/options?status=0&slug=Alpha%20&slug=beta&page=1&per_page=2",
		"/admin/projects/options?id=501&per_page=1",
		"/projects/options?keyword=choice-3&page=26&per_page=20",
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, makeGetRequest(path))
		if w.Code != http.StatusOK {
			t.Fatalf("选项请求失败 %s：%s", path, w.Body.String())
		}
	}
	if len(filters) != 3 || filters[0].Status != "1" || !slices.Equal(filters[0].Slugs, []string{"Alpha ", "beta"}) ||
		filters[1].Status != "" || filters[1].ID == nil || *filters[1].ID != 501 || filters[1].PerPage != 1 ||
		filters[2].Keyword != "choice-3" || filters[2].Page != 26 || filters[2].PerPage != 20 {
		t.Fatalf("选项参数或公开范围错误：%+v", filters)
	}
}

func TestPublicProjectVisibility(t *testing.T) {
	hidden := model.Project{ID: 1, Slug: "hidden", Name: "Private project", Country: "Secret", Status: 0}
	one := model.Project{ID: 2, Slug: "one", Name: "First", Country: "A", Status: 1}
	two := model.Project{ID: 3, Slug: "two", Name: "Second", Country: "B", Status: 1}
	repo := &handlerMockProjectRepo{
		findBySlug: func(slug string) (*model.Project, error) { return &hidden, nil },
		findBySlugs: func(slugs []string) ([]model.Project, error) {
			if len(slugs) == 2 {
				return []model.Project{one, hidden}, nil
			}
			return []model.Project{one, hidden, two}, nil
		},
	}
	h := &Handler{svc: &service.Service{Project: testProjectService(t, repo)}}
	r := gin.New()
	r.GET("/projects/:slug", h.GetProject)
	r.GET("/projects/compare", h.CompareProjects)
	for _, tc := range []struct {
		path string
		want int
	}{
		{"/projects/hidden", http.StatusNotFound},
		{"/projects/compare?slugs=one,hidden", http.StatusBadRequest},
		{"/projects/compare?slugs=one,hidden,two&fields=country", http.StatusOK},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, makeGetRequest(tc.path))
		body := w.Body.String()
		if w.Code != tc.want || strings.Contains(body, hidden.Slug) || strings.Contains(body, hidden.Name) || strings.Contains(body, hidden.Country) {
			t.Errorf("%s: got %d %s", tc.path, w.Code, body)
		}
		if tc.want == http.StatusOK && !strings.Contains(body, `"values":["A","B"]`) {
			t.Errorf("comparison values out of sync: %s", body)
		}
	}
}
