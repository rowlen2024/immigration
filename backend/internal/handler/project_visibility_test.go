package handler

import (
	"net/http"
	"net/http/httptest"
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
		h := &Handler{svc: &service.Service{Project: service.NewProjectService(repo, nil)}}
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
	h := &Handler{svc: &service.Service{Project: service.NewProjectService(repo, nil)}}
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
