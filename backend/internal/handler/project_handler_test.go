package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// handlerMockProjectRepo implements repository.ProjectRepository.
type handlerMockProjectRepo struct {
	findByID              func(id uint64) (*model.Project, error)
	findBySlug            func(slug string) (*model.Project, error)
	findAll               func(filter repository.ProjectFilter) ([]model.Project, int64, error)
	findOptions           func(filter repository.ProjectFilter) ([]repository.ProjectOptionRow, int64, error)
	findBySlugs           func(slugs []string) ([]model.Project, error)
	create                func(project *model.Project) error
	update                func(project *model.Project) error
	unpublish             func(id uint64) error
	delete                func(id uint64) error
	findNews              func(projectID uint64) ([]model.Page, error)
	addNews               func(projectID uint64, pageIDs []uint64) error
	removeNews            func(projectID, pageID uint64) error
	deleteNewsByProjectID func(projectID uint64) error
}

func (m *handlerMockProjectRepo) FindByID(id uint64) (*model.Project, error) {
	if m.findByID != nil {
		return m.findByID(id)
	}
	return nil, nil
}
func (m *handlerMockProjectRepo) FindBySlug(slug string) (*model.Project, error) {
	if m.findBySlug != nil {
		return m.findBySlug(slug)
	}
	return nil, errors.New("not found")
}
func (m *handlerMockProjectRepo) FindPublishedBySlug(slug string) (*model.Project, error) {
	return m.FindBySlug(slug)
}
func (m *handlerMockProjectRepo) FindAll(filter repository.ProjectFilter) ([]model.Project, int64, error) {
	if m.findAll != nil {
		return m.findAll(filter)
	}
	return nil, 0, nil
}
func (m *handlerMockProjectRepo) FindOptions(filter repository.ProjectFilter) ([]repository.ProjectOptionRow, int64, error) {
	if m.findOptions != nil {
		return m.findOptions(filter)
	}
	return nil, 0, nil
}
func (m *handlerMockProjectRepo) FindBySlugs(slugs []string) ([]model.Project, error) {
	if m.findBySlugs != nil {
		return m.findBySlugs(slugs)
	}
	return nil, nil
}
func (m *handlerMockProjectRepo) Create(project *model.Project) error {
	if m.create != nil {
		return m.create(project)
	}
	return nil
}
func (m *handlerMockProjectRepo) CreateWithCategories(project *model.Project, _ []uint64, _ *int8) error {
	return m.Create(project)
}
func (m *handlerMockProjectRepo) Update(project *model.Project) error {
	if m.update != nil {
		return m.update(project)
	}
	return nil
}
func (m *handlerMockProjectRepo) UpdateWithCategories(project *model.Project, _ []uint64) error {
	return m.Update(project)
}
func (m *handlerMockProjectRepo) Unpublish(id uint64) error {
	if m.unpublish != nil {
		return m.unpublish(id)
	}
	return nil
}
func (m *handlerMockProjectRepo) Delete(id uint64) error {
	if m.delete != nil {
		return m.delete(id)
	}
	return nil
}
func (m *handlerMockProjectRepo) FindNews(projectID uint64) ([]model.Page, error) {
	if m.findNews != nil {
		return m.findNews(projectID)
	}
	return nil, nil
}
func (m *handlerMockProjectRepo) AddNews(projectID uint64, pageIDs []uint64) error {
	if m.addNews != nil {
		return m.addNews(projectID, pageIDs)
	}
	return nil
}
func (m *handlerMockProjectRepo) RemoveNews(projectID, pageID uint64) error {
	if m.removeNews != nil {
		return m.removeNews(projectID, pageID)
	}
	return nil
}
func (m *handlerMockProjectRepo) DeleteNewsByProjectID(projectID uint64) error {
	if m.deleteNewsByProjectID != nil {
		return m.deleteNewsByProjectID(projectID)
	}
	return nil
}

func TestProjectHandler_ListProjects(t *testing.T) {
	mockRepo := &handlerMockProjectRepo{
		findAll: func(filter repository.ProjectFilter) ([]model.Project, int64, error) {
			if filter.Country != "Canada" || filter.Name != "invest" {
				t.Errorf("expected country/name filters Canada/invest, got %q/%q", filter.Country, filter.Name)
			}
			if filter.Page != 1 || filter.PerPage != 10 {
				t.Errorf("expected pagination 1/10, got %d/%d", filter.Page, filter.PerPage)
			}
			return []model.Project{
				{ID: 1, Name: "Project A", Slug: "project-a", Status: 1},
				{ID: 2, Name: "Project B", Slug: "project-b", Status: 1},
			}, 2, nil
		},
	}

	projectSvc := service.NewProjectService(mockRepo, nil)
	h := &Handler{svc: &service.Service{Project: projectSvc}}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = makeGetRequest("/api/v1/projects?country=Canada&name=invest&page=1&per_page=10")

	h.ListProjects(c)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d, body: %s", w.Code, w.Body.String())
	}

	var resp dto.PaginatedResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}
	if resp.Code != 200 {
		t.Errorf("expected response code 200, got %d", resp.Code)
	}
}

func TestProjectHandler_ListProjects_InvalidPagination(t *testing.T) {
	h := &Handler{svc: &service.Service{Project: service.NewProjectService(&handlerMockProjectRepo{}, nil)}}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = makeGetRequest("/api/v1/projects?page=1&per_page=101")

	h.ListProjects(c)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d, body: %s", w.Code, w.Body.String())
	}
}

func TestProjectHandler_GetProject_Success(t *testing.T) {
	avatar := uploadTestImage(t, service.UploadContextTestimonial, 0)
	mockRepo := &handlerMockProjectRepo{
		findBySlug: func(slug string) (*model.Project, error) {
			return &model.Project{
				ID: 1, Name: "Test Project", Slug: slug, Status: 1,
				Testimonials: []model.Testimonial{{AvatarURL: avatar.URL + "?v=1.2"}},
			}, nil
		},
	}

	projectSvc := service.NewProjectService(mockRepo, nil)
	h := &Handler{svc: &service.Service{Project: projectSvc}}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = makeGetRequest("/api/v1/projects/test-project")
	c.Params = gin.Params{{Key: "slug", Value: "test-project"}}

	h.GetProject(c)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d, body: %s", w.Code, w.Body.String())
	}

	var resp struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}
	if resp.Data["news"] != nil || string(resp.Data["name"]) != `"Test Project"` {
		t.Fatalf("expected a project without a news key: %s", w.Body.String())
	}
	var reviews []model.Testimonial
	if err := json.Unmarshal(resp.Data["testimonials"], &reviews); err != nil || len(reviews) != 1 ||
		reviews[0].AvatarVariants["thumb"].URL != avatar.URL+"_thumb.webp?v=1.2" {
		t.Fatalf("missing avatar variant: %s", w.Body.String())
	}
}

func TestProjectHandler_PublicNewsCards(t *testing.T) {
	// Use a full model so the response stays bounded even if a preload changes.
	news := make([]model.Page, 8)
	for i := range news {
		news[i] = model.Page{
			ID: uint64(i + 1), Title: "Article", Slug: "news", Status: "published",
			Content: "full article", MetaDescription: "metadata", CreatedAt: time.Unix(1000, 0),
		}
	}
	news[0].CoverImage = uploadTestImage(t, service.UploadContextPageCover, 0).URL
	repo := &handlerMockProjectRepo{findBySlug: func(slug string) (*model.Project, error) {
		return &model.Project{ID: 1, Slug: slug, Status: 1, News: news}, nil
	}}
	h := &Handler{svc: &service.Service{Project: service.NewProjectService(repo, nil)}}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = makeGetRequest("/api/v1/projects/news-demo")
	c.Params = gin.Params{{Key: "slug", Value: "news-demo"}}
	h.GetProject(c)

	var response struct {
		Data struct {
			News []map[string]json.RawMessage `json:"news"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil || w.Code != http.StatusOK || len(response.Data.News) != len(news) {
		t.Fatalf("expected all cards for client-side pagination: %v, %s", err, w.Body.String())
	}
	for i, card := range response.Data.News {
		fields := []string{"id", "title", "slug", "cover_image", "created_at"}
		if i == 0 {
			fields = append(fields, "cover_image_variants")
		}
		if len(card) != len(fields) {
			t.Fatalf("unexpected fields in card %d: %s", i, card)
		}
		for _, key := range fields {
			if card[key] == nil {
				t.Errorf("card %d is missing %s", i, key)
			}
		}
	}
}

func TestProjectHandler_GetProject_NotFound(t *testing.T) {
	mockRepo := &handlerMockProjectRepo{
		findBySlug: func(slug string) (*model.Project, error) {
			return nil, errors.New("record not found")
		},
	}

	projectSvc := service.NewProjectService(mockRepo, nil)
	h := &Handler{svc: &service.Service{Project: projectSvc}}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = makeGetRequest("/api/v1/projects/nonexistent")
	c.Params = gin.Params{{Key: "slug", Value: "nonexistent"}}

	h.GetProject(c)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected status 404, got %d", w.Code)
	}
}

func TestProjectHandler_GetProject_MissingSlug(t *testing.T) {
	h := &Handler{}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = makeGetRequest("/api/v1/projects/")
	// No params set - slug is empty

	h.GetProject(c)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", w.Code)
	}
}

func TestProjectHandler_CompareProjects_Success(t *testing.T) {
	mockRepo := &handlerMockProjectRepo{
		findBySlugs: func(slugs []string) ([]model.Project, error) {
			return []model.Project{
				{ID: 1, Name: "Project A", Slug: "a", Status: 1},
				{ID: 2, Name: "Project B", Slug: "b", Status: 1},
			}, nil
		},
	}

	projectSvc := service.NewProjectService(mockRepo, nil)
	h := &Handler{svc: &service.Service{Project: projectSvc}}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = makeGetRequest("/api/v1/projects/compare?slugs=a,b")

	h.CompareProjects(c)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d, body: %s", w.Code, w.Body.String())
	}

	var resp dto.Response
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}
	if resp.Code != 200 {
		t.Errorf("expected response code 200, got %d", resp.Code)
	}
}

func TestProjectHandler_CompareProjects_NoSlugs(t *testing.T) {
	h := &Handler{}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = makeGetRequest("/api/v1/projects/compare")

	h.CompareProjects(c)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected status 400 for missing slugs, got %d", w.Code)
	}
}

func TestProjectHandler_CompareProjects_TooMany(t *testing.T) {
	mockRepo := &handlerMockProjectRepo{}
	projectSvc := service.NewProjectService(mockRepo, nil)
	h := &Handler{svc: &service.Service{Project: projectSvc}}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = makeGetRequest("/api/v1/projects/compare?slugs=a,b,c,d,e,f")

	h.CompareProjects(c)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected status 400 for too many slugs, got %d", w.Code)
	}
}

func TestProjectHandler_CompareProjects_ThreeWay(t *testing.T) {
	mockRepo := &handlerMockProjectRepo{
		findBySlugs: func(slugs []string) ([]model.Project, error) {
			return []model.Project{
				{ID: 1, Name: "Project A", Slug: "a", Status: 1, InvestmentAmount: "100万", ProcessingPeriod: "12月", TargetCrowd: "投资者"},
				{ID: 2, Name: "Project B", Slug: "b", Status: 1, InvestmentAmount: "200万", ProcessingPeriod: "24月", TargetCrowd: "企业家"},
				{ID: 3, Name: "Project C", Slug: "c", Status: 1, InvestmentAmount: "300万", ProcessingPeriod: "36月", TargetCrowd: "高净值"},
			}, nil
		},
	}
	projectSvc := service.NewProjectService(mockRepo, nil)
	h := &Handler{svc: &service.Service{Project: projectSvc}}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = makeGetRequest("/api/v1/projects/compare?slugs=a,b,c")

	h.CompareProjects(c)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d, body: %s", w.Code, w.Body.String())
	}

	var body map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}
	data := body["data"].(map[string]interface{})
	projects := data["projects"].([]interface{})
	if len(projects) != 3 {
		t.Errorf("expected 3 projects in response, got %d", len(projects))
	}
	rows := data["rows"].([]interface{})
	firstRow := rows[0].(map[string]interface{})
	values := firstRow["values"].([]interface{})
	if len(values) != 3 {
		t.Errorf("expected 3 values per row, got %d", len(values))
	}
}

func TestProjectHandler_AdminListProjects_Success(t *testing.T) {
	mockRepo := &handlerMockProjectRepo{
		findAll: func(filter repository.ProjectFilter) ([]model.Project, int64, error) {
			return []model.Project{
				{ID: 1, Name: "Project A", Slug: "project-a"},
				{ID: 2, Name: "Project B", Slug: "project-b"},
			}, 2, nil
		},
	}

	projectSvc := service.NewProjectService(mockRepo, nil)
	h := &Handler{svc: &service.Service{Project: projectSvc}}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = makeGetRequest("/api/v1/admin/projects?page=1&per_page=10")

	h.AdminListProjects(c)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d, body: %s", w.Code, w.Body.String())
	}

	var resp dto.PaginatedResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}
	if resp.Code != 200 {
		t.Errorf("expected response code 200, got %d", resp.Code)
	}
}

func TestProjectHandler_CreateProject_Success(t *testing.T) {
	var createdPinned bool
	mockRepo := &handlerMockProjectRepo{
		create: func(project *model.Project) error {
			createdPinned = project.IsPinned
			project.ID = 99
			return nil
		},
	}

	projectSvc := service.NewProjectService(mockRepo, nil)
	h := &Handler{svc: &service.Service{Project: projectSvc}}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = makePostRequest("/api/v1/admin/projects", model.Project{
		Name:     "New Test Project",
		Slug:     "new-test-project",
		IsPinned: true,
	})

	h.CreateProject(c)

	if w.Code != http.StatusCreated {
		t.Errorf("expected status 201, got %d, body: %s", w.Code, w.Body.String())
	}
	if !createdPinned {
		t.Error("expected create handler to bind is_pinned")
	}
}

func TestProjectHandler_CreateProject_InvalidJSON(t *testing.T) {
	h := &Handler{}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/projects", nil)
	c.Request.Header.Set("Content-Type", "application/json")

	h.CreateProject(c)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected status 400 for invalid JSON, got %d", w.Code)
	}
}

func TestProjectHandler_CreateProject_MissingFields(t *testing.T) {
	mockRepo := &handlerMockProjectRepo{}
	projectSvc := service.NewProjectService(mockRepo, nil)
	h := &Handler{svc: &service.Service{Project: projectSvc}}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	// Send project with empty name and slug
	c.Request = makePostRequest("/api/v1/admin/projects", model.Project{
		Name: "",
		Slug: "",
	})

	h.CreateProject(c)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected status 400 for missing fields, got %d", w.Code)
	}
}

func TestProjectHandler_UpdateProject_InvalidID(t *testing.T) {
	h := &Handler{}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = makePostRequest("/api/v1/admin/projects/abc", model.Project{})
	c.Params = gin.Params{{Key: "id", Value: "abc"}}

	h.UpdateProject(c)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected status 400 for invalid id, got %d", w.Code)
	}
}

func TestProjectHandler_UpdateProject_Success(t *testing.T) {
	var updatedPinned bool
	mockRepo := &handlerMockProjectRepo{
		findByID: func(id uint64) (*model.Project, error) {
			return &model.Project{ID: 5, Name: "Old Name", Slug: "old-slug"}, nil
		},
		findBySlug: func(slug string) (*model.Project, error) {
			return nil, errors.New("not found")
		},
		update: func(project *model.Project) error {
			updatedPinned = project.IsPinned
			return nil
		},
	}

	projectSvc := service.NewProjectService(mockRepo, nil)
	h := &Handler{svc: &service.Service{Project: projectSvc}}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = makePostRequest("/api/v1/admin/projects/5", model.Project{
		Name:     "Updated Name",
		Slug:     "updated-slug",
		IsPinned: true,
	})
	c.Params = gin.Params{{Key: "id", Value: "5"}}

	h.UpdateProject(c)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d, body: %s", w.Code, w.Body.String())
	}
	if !updatedPinned {
		t.Error("expected update handler to bind is_pinned")
	}
	if !strings.Contains(w.Body.String(), `"is_pinned":true`) {
		t.Errorf("expected response to include is_pinned, body: %s", w.Body.String())
	}
}

func TestProjectHandler_UnpublishProject(t *testing.T) {
	for _, tc := range []struct {
		name string
		id   string
		err  error
		want int
	}{
		{"success", "5", nil, http.StatusOK},
		{"invalid", "abc", nil, http.StatusBadRequest},
		{"zero", "0", nil, http.StatusBadRequest},
		{"missing", "5", gorm.ErrRecordNotFound, http.StatusNotFound},
		{"database failure", "5", errors.New("database failure"), http.StatusInternalServerError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls int
			repo := &handlerMockProjectRepo{unpublish: func(id uint64) error {
				calls++
				if id != 5 {
					t.Fatalf("unexpected project ID %d", id)
				}
				return tc.err
			}}
			h := &Handler{svc: &service.Service{Project: service.NewProjectService(repo, nil)}}
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/admin/projects/"+tc.id+"/unpublish", nil)
			c.Params = gin.Params{{Key: "id", Value: tc.id}}
			h.UnpublishProject(c)

			var resp dto.Response
			if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
				t.Fatal(err)
			}
			if w.Code != tc.want || resp.Code != tc.want || resp.Data != nil {
				t.Fatalf("unexpected response %d: %s", w.Code, w.Body.String())
			}
			if tc.want == http.StatusBadRequest && calls != 0 || tc.want != http.StatusBadRequest && calls != 1 {
				t.Fatalf("unexpected unpublish calls: %d", calls)
			}
		})
	}
}

func TestProjectHandler_DeleteProject_InvalidID(t *testing.T) {
	h := &Handler{}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = makeGetRequest("/api/v1/admin/projects/abc")
	c.Params = gin.Params{{Key: "id", Value: "abc"}}

	h.DeleteProject(c)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected status 400 for invalid id, got %d", w.Code)
	}
}

func TestProjectHandler_DeleteProject_Success(t *testing.T) {
	mockRepo := &handlerMockProjectRepo{
		delete: func(id uint64) error {
			return nil
		},
	}

	projectSvc := service.NewProjectService(mockRepo, nil)
	h := &Handler{svc: &service.Service{Project: projectSvc}}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = makeGetRequest("/api/v1/admin/projects/5")
	c.Params = gin.Params{{Key: "id", Value: "5"}}

	h.DeleteProject(c)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d, body: %s", w.Code, w.Body.String())
	}
}

func TestProjectHandler_ListProjects_ServiceError(t *testing.T) {
	mockRepo := &handlerMockProjectRepo{
		findAll: func(filter repository.ProjectFilter) ([]model.Project, int64, error) {
			return nil, 0, errors.New("db error")
		},
	}

	projectSvc := service.NewProjectService(mockRepo, nil)
	h := &Handler{svc: &service.Service{Project: projectSvc}}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = makeGetRequest("/api/v1/projects?page=1&per_page=10")

	h.ListProjects(c)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("expected status 500, got %d, body: %s", w.Code, w.Body.String())
	}
}

func (m *handlerMockProjectRepo) FindBySlugsLight(slugs []string) ([]model.Project, error) {
	return nil, nil
}

func (m *handlerMockProjectRepo) FindByIDsLight(ids []uint64) ([]model.Project, error) {
	return nil, nil
}
func (m *handlerMockProjectRepo) FindFeaturedByIDs(ids []uint64) ([]model.Project, error) {
	return m.FindByIDsLight(ids)
}
func (m *handlerMockProjectRepo) FindAllCoverImages() ([]string, error)            { return nil, nil }
func (m *handlerMockProjectRepo) Count() (int64, error)                            { return 0, nil }
func (m *handlerMockProjectRepo) CountByRange(start, end time.Time) (int64, error) { return 0, nil }
