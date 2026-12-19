package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func TestAdminPageProjects(t *testing.T) {
	const path = "/admin/pages/8/projects"
	var filter repository.PageProjectFilter
	var added []uint64
	repo := &handlerMockPageRepo{
		findNewsProjectsFn: func(id uint64, f repository.PageProjectFilter) ([]model.Project, int64, error) {
			if id != 8 {
				return nil, 0, gorm.ErrRecordNotFound
			}
			filter = f
			return []model.Project{{ID: 3, Name: "测试", Slug: "example", Status: 0, PolicyText: "private"}}, 37, nil
		},
		addNewsProjectsFn: func(id uint64, ids []uint64) error {
			if id != 8 {
				return gorm.ErrRecordNotFound
			}
			if slices.Contains(ids, uint64(99)) {
				return repository.ErrInvalidPageProjects
			}
			added = ids
			return nil
		},
	}
	h := &Handler{svc: &service.Service{Page: service.NewPageService(repo, nil)}}
	r := gin.New()
	r.GET("/admin/pages/:id/projects", h.AdminListPageProjects)
	r.POST("/admin/pages/:id/projects", h.AddPageProjects)
	request := func(method, url, body string, want int) string {
		t.Helper()
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(method, url, strings.NewReader(body)))
		if w.Code != want {
			t.Fatalf("%s %s %s: got %d, want %d: %s", method, url, body, w.Code, want, w.Body)
		}
		return w.Body.String()
	}
	for _, tc := range []struct {
		query string
		want  repository.PageProjectFilter
	}{
		{"", repository.PageProjectFilter{Page: 1, PerPage: 20, Linked: true}},
		{"?page=2&per_page=10&linked=false&name=abc", repository.PageProjectFilter{Page: 2, PerPage: 10, Name: "abc"}},
	} {
		body := request(http.MethodGet, path+tc.query, "", 200)
		var resp struct {
			Data       []map[string]any `json:"data"`
			Pagination dto.Pagination   `json:"pagination"`
		}
		if err := json.Unmarshal([]byte(body), &resp); err != nil {
			t.Fatal(err)
		}
		if filter != tc.want || resp.Pagination != (dto.Pagination{Page: tc.want.Page, PerPage: tc.want.PerPage, Total: 37}) {
			t.Fatalf("query %q: filter %+v, body %s", tc.query, filter, body)
		}
		if len(resp.Data) != 1 || len(resp.Data[0]) != 4 || resp.Data[0]["id"] != float64(3) ||
			resp.Data[0]["name"] != "测试" || resp.Data[0]["slug"] != "example" || resp.Data[0]["status"] != float64(0) {
			t.Fatalf("unexpected project fields: %s", body)
		}
	}
	for _, query := range []string{"?linked=bad", "?page=0", "?per_page=101", "?page=9223372036854775807"} {
		request(http.MethodGet, path+query, "", 400)
	}
	request(http.MethodGet, "/admin/pages/0/projects", "", 400)
	request(http.MethodGet, "/admin/pages/9/projects", "", 404)
	for _, body := range []string{`{}`, `{"project_ids":[]}`, `{"project_ids":[0]}`, `{"project_ids":[-1]}`, `{"project_ids":[99]}`} {
		request(http.MethodPost, path, body, 400)
	}
	request(http.MethodPost, "/admin/pages/9/projects", `{"project_ids":[1]}`, 404)
	request(http.MethodPost, path, `{"project_ids":[5,3,5]}`, 200)
	if !slices.Equal(added, []uint64{5, 3}) {
		t.Fatalf("unexpected project IDs: %v", added)
	}
}
