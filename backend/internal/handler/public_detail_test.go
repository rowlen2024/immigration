package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/service"
)

type detailPageRepo struct {
	handlerMockPageRepo
	projectsErr error
}

func (r *detailPageRepo) FindProjectsByPageID(uint64) ([]model.PageProject, error) {
	return nil, r.projectsErr
}

type detailProjectRepo struct {
	handlerMockProjectRepo
	linksErr error
}

func (r *detailProjectRepo) FindBySlugsLight([]string) ([]model.Project, error) {
	return nil, r.linksErr
}

type detailCaseRepo struct {
	handlerMockCaseRepo
	err error
}

func (r *detailCaseRepo) FindBySlug(slug string) (*model.Case, error) {
	if r.err != nil {
		return nil, r.err
	}
	return &model.Case{ID: 1, Name: "Example", Slug: slug}, nil
}

func TestPublicDetailErrors(t *testing.T) {
	outage := errors.New("test-only database failure")
	missing := fmt.Errorf("query: %w", gorm.ErrRecordNotFound)
	for _, tc := range []struct {
		name                       string
		mainErr, errorLoadingLinks error
		want                       int
	}{
		{"visible", nil, nil, http.StatusOK},
		{"missing", missing, nil, http.StatusNotFound},
		{"unavailable", outage, nil, http.StatusInternalServerError},
		{"linksUnavailable", nil, outage, http.StatusInternalServerError},
	} {
		pages := &detailPageRepo{projectsErr: tc.errorLoadingLinks}
		pages.findBySlug = func(slug string) (*model.Page, error) {
			if tc.mainErr != nil {
				return nil, tc.mainErr
			}
			return &model.Page{ID: 1, Slug: slug, Status: "published"}, nil
		}
		projects := &detailProjectRepo{linksErr: tc.errorLoadingLinks}
		projects.findBySlug = func(slug string) (*model.Project, error) {
			if tc.mainErr != nil {
				return nil, tc.mainErr
			}
			return &model.Project{ID: 1, Slug: slug, Status: 1, CompareConfig: &model.CompareConfig{CompareWith: []byte(`["one","two"]`)}}, nil
		}
		h := &Handler{svc: &service.Service{
			Page:    service.NewPageService(pages, nil),
			Project: service.NewProjectService(projects, nil),
			Case:    service.NewCaseService(&detailCaseRepo{err: tc.mainErr}, nil),
		}}
		r := gin.New()
		r.GET("/pages/*slug", h.GetPage)
		r.GET("/projects/:slug", h.GetProject)
		r.GET("/cases/:slug", h.GetCase)
		paths := []string{"/pages/nested/article", "/projects/project"}
		if tc.errorLoadingLinks == nil {
			paths = append(paths, "/cases/client")
		}
		for _, path := range paths {
			t.Run(tc.name+path, func(t *testing.T) {
				w := httptest.NewRecorder()
				r.ServeHTTP(w, makeGetRequest(path))
				var body dto.Response
				if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
					t.Fatal(err)
				}
				if w.Code != tc.want || body.Code != tc.want || strings.Contains(w.Body.String(), outage.Error()) {
					t.Fatalf("expected HTTP and body code %d without internal details, got %d %s", tc.want, w.Code, w.Body.String())
				}
			})
		}
	}
}
