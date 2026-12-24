package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service"
	"mygo-immigration/backend/internal/service/snapshot"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// handlerMockPageRepo implements repository.PageRepository.
type handlerMockPageRepo struct {
	// nav 是传入页面编辑事务的导航仓储。
	nav                 repository.NavigationRepository
	findAllFn           func(repository.PageFilter) ([]model.Page, int64, error)
	findByIDFn          func(id uint64) (*model.Page, error)
	findBySlug          func(slug string) (*model.Page, error)
	createFn            func(page *model.Page) error
	updateFn            func(page *model.Page) error
	findRelatedBySlugFn func(slug string, limit int) ([]model.Page, error)
	findNewsProjectsFn  func(uint64, repository.PageProjectFilter) ([]model.Project, int64, error)
	addNewsProjectsFn   func(uint64, []uint64) error
	// findAuditSourcesFn 返回复查清单中已发布文章的编辑底稿和位置。
	findAuditSourcesFn func([]uint64) ([]repository.PageAuditRow, error)
}

// FindAuditSources 将请求中的编号顺序交给测试核对。
func (m *handlerMockPageRepo) FindAuditSources(ids []uint64) ([]repository.PageAuditRow, error) {
	return m.findAuditSourcesFn(ids)
}

func (m *handlerMockPageRepo) FindByID(id uint64) (*model.Page, error) {
	if m.findByIDFn != nil {
		return m.findByIDFn(id)
	}
	return nil, nil
}

func (m *handlerMockPageRepo) FindBySlug(slug string) (*model.Page, error) {
	return m.findBySlug(slug)
}
func (m *handlerMockPageRepo) FindAll(filter repository.PageFilter) ([]model.Page, int64, error) {
	if m.findAllFn != nil {
		return m.findAllFn(filter)
	}
	return nil, 0, nil
}
func (m *handlerMockPageRepo) FindOptions(filter repository.PageFilter) ([]repository.PageOptionRow, int64, error) {
	return nil, 0, nil
}
func (m *handlerMockPageRepo) FindBySlugPublished(slug string) (*model.Page, error) {
	return m.findBySlug(slug)
}
func (m *handlerMockPageRepo) FindRelatedBySlug(slug string, limit int) ([]model.Page, error) {
	if m.findRelatedBySlugFn != nil {
		return m.findRelatedBySlugFn(slug, limit)
	}
	return nil, nil
}
func (m *handlerMockPageRepo) FindProjectsByPageID(uint64) ([]model.PageProject, error) {
	return nil, nil
}
func (m *handlerMockPageRepo) FindNewsProjects(id uint64, filter repository.PageProjectFilter) ([]model.Project, int64, error) {
	return m.findNewsProjectsFn(id, filter)
}
func (m *handlerMockPageRepo) AddNewsProjects(id uint64, ids []uint64) error {
	return m.addNewsProjectsFn(id, ids)
}
func (m *handlerMockPageRepo) Create(page *model.Page) error {
	if m.createFn != nil {
		return m.createFn(page)
	}
	return nil
}
func (m *handlerMockPageRepo) save(page *model.Page) error {
	if m.updateFn != nil {
		return m.updateFn(page)
	}
	return nil
}
func (m *handlerMockPageRepo) Edit(id uint64, change repository.PageChange) (*model.Page, error) {
	page, err := m.FindByID(id)
	if err != nil {
		return nil, err
	}
	next := *page
	if err := change(&next, m, m.nav); err != nil {
		return nil, err
	}
	return &next, m.save(&next)
}
func (m *handlerMockPageRepo) UpdateStatus(id uint64, status string, check func(model.Page) error) error {
	page, err := m.FindByID(id)
	if err != nil {
		return err
	}
	if err := check(*page); err != nil || status == page.Status {
		return err
	}
	next := *page
	next.Status = status
	return m.save(&next)
}
func (m *handlerMockPageRepo) Delete(id uint64) error                           { return nil }
func (m *handlerMockPageRepo) Search(keyword string) ([]model.Page, error)      { return nil, nil }
func (m *handlerMockPageRepo) FindAllCoverImages() ([]string, error)            { return nil, nil }
func (m *handlerMockPageRepo) FindAllContents() ([]string, error)               { return nil, nil }
func (m *handlerMockPageRepo) Count() (int64, error)                            { return 0, nil }
func (m *handlerMockPageRepo) CountByRange(start, end time.Time) (int64, error) { return 0, nil }

func TestPageHandler_GetPage_Success(t *testing.T) {
	mockRepo := &handlerMockPageRepo{
		findBySlug: func(slug string) (*model.Page, error) {
			return &model.Page{
				ID:      1,
				Title:   "About Us",
				Slug:    slug,
				Content: "<p>About content</p>",
				Status:  "published",
			}, nil
		},
	}

	pageSvc := testPageService(t, mockRepo)
	h := &Handler{svc: &service.Service{Page: pageSvc}}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = makeGetRequest("/api/v1/pages/about")
	c.Params = gin.Params{{Key: "slug", Value: "about"}}

	h.GetPage(c)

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

func TestPageHandler_GetPage_NotFound(t *testing.T) {
	mockRepo := &handlerMockPageRepo{
		findBySlug: func(slug string) (*model.Page, error) {
			return nil, gorm.ErrRecordNotFound
		},
	}

	pageSvc := testPageService(t, mockRepo)
	h := &Handler{svc: &service.Service{Page: pageSvc}}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = makeGetRequest("/api/v1/pages/nonexistent")
	c.Params = gin.Params{{Key: "slug", Value: "nonexistent"}}

	h.GetPage(c)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected status 404, got %d, body: %s", w.Code, w.Body.String())
	}
}

func TestPageHandler_GetPage_MissingSlug(t *testing.T) {
	h := &Handler{}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = makeGetRequest("/api/v1/pages/")

	h.GetPage(c)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", w.Code)
	}
}

func TestPageHandler_GetRelatedPages(t *testing.T) {
	mockRepo := &handlerMockPageRepo{findRelatedBySlugFn: func(slug string, limit int) ([]model.Page, error) {
		if slug != "current-news" || limit != 4 {
			t.Fatalf("unexpected query: slug=%q limit=%d", slug, limit)
		}
		return []model.Page{{ID: 2, Title: "Related", Slug: "related"}}, nil
	}}
	h := &Handler{svc: &service.Service{Page: testPageService(t, mockRepo)}}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = makeGetRequest("/api/v1/related-pages?slug=current-news")
	h.GetRelatedPages(c)

	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"slug":"related"`) {
		t.Fatalf("unexpected response: status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestPageHandler_GetRelatedPages_MissingSlug(t *testing.T) {
	h := &Handler{}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = makeGetRequest("/api/v1/related-pages")

	h.GetRelatedPages(c)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", w.Code)
	}
}

func TestPageHandler_GetRelatedPages_EmptyArray(t *testing.T) {
	mockRepo := &handlerMockPageRepo{findRelatedBySlugFn: func(string, int) ([]model.Page, error) {
		return []model.Page{}, nil
	}}
	h := &Handler{svc: &service.Service{Page: testPageService(t, mockRepo)}}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = makeGetRequest("/api/v1/related-pages?slug=current-news")

	h.GetRelatedPages(c)

	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"data":[]`) {
		t.Fatalf("expected HTTP 200 with empty data array, got status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestPageHandler_GetRelatedPages_NotFound(t *testing.T) {
	mockRepo := &handlerMockPageRepo{findRelatedBySlugFn: func(string, int) ([]model.Page, error) {
		return nil, gorm.ErrRecordNotFound
	}}
	h := &Handler{svc: &service.Service{Page: testPageService(t, mockRepo)}}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = makeGetRequest("/api/v1/related-pages?slug=missing")

	h.GetRelatedPages(c)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d", w.Code)
	}
}

func TestPageHandler_GetRelatedPages_RepositoryError(t *testing.T) {
	mockRepo := &handlerMockPageRepo{findRelatedBySlugFn: func(string, int) ([]model.Page, error) {
		return nil, errors.New("query failed")
	}}
	h := &Handler{svc: &service.Service{Page: testPageService(t, mockRepo)}}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = makeGetRequest("/api/v1/related-pages?slug=current-news")

	h.GetRelatedPages(c)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %d", w.Code)
	}
}

func TestPageHandler_CreatePage_BindsPinned(t *testing.T) {
	var createdPinned bool
	mockRepo := &handlerMockPageRepo{
		findBySlug: func(string) (*model.Page, error) { return nil, errors.New("not found") },
		createFn: func(page *model.Page) error {
			createdPinned = page.IsPinned
			page.ID = 99
			return nil
		},
	}

	pageSvc := testPageService(t, mockRepo)
	h := &Handler{svc: &service.Service{Page: pageSvc}}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = makePostRequest("/api/v1/admin/pages", dto.CreatePageRequest{
		Title:    "New Page",
		Slug:     "new-page",
		IsPinned: true,
	})

	h.CreatePage(c)

	if w.Code != http.StatusCreated {
		t.Errorf("expected status 201, got %d, body: %s", w.Code, w.Body.String())
	}
	if !createdPinned {
		t.Error("expected create handler to bind is_pinned")
	}
	if !strings.Contains(w.Body.String(), `"is_pinned":true`) {
		t.Errorf("expected response to include is_pinned, body: %s", w.Body.String())
	}
}

func TestPageHandler_CreatePage_IgnoresServerManagedFields(t *testing.T) {
	var received *model.Page
	mockRepo := &handlerMockPageRepo{
		createFn: func(page *model.Page) error {
			copyPage := *page
			received = &copyPage
			page.ID = 99
			return nil
		},
	}

	pageSvc := testPageService(t, mockRepo)
	h := &Handler{svc: &service.Service{Page: pageSvc}}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = makePostRequest("/api/v1/admin/pages", map[string]interface{}{
		"id":               123,
		"title":            "adadfsfsfsdgdhfjh",
		"slug":             "adadfsfsfsdgdhfjh",
		"content":          "<p>ggggggggggggggggggggggggdfgdfytjttttttttttttttttttttttttttttttttttttt</p>",
		"cover_image":      "/uploads/1784084792587275333.png",
		"meta_title":       "",
		"meta_description": "",
		"template":         "default",
		"page_type":        "default",
		"status":           "draft",
		"is_pinned":        false,
		"tags":             []string{},
		"created_at":       "",
		"updated_at":       "",
	})

	h.CreatePage(c)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected status 201, got %d, body: %s", w.Code, w.Body.String())
	}
	if received == nil {
		t.Fatal("expected repository to receive page")
	}
	if received.ID != 0 || !received.CreatedAt.IsZero() || !received.UpdatedAt.IsZero() {
		t.Fatalf("expected server-managed fields to remain zero, got ID=%d created_at=%v updated_at=%v", received.ID, received.CreatedAt, received.UpdatedAt)
	}
}

func TestPageHandler_UpdatePage_BindsPinned(t *testing.T) {
	var updatedPinned bool
	original := model.Page{ID: 5, Title: "Old", Slug: "old"}
	mockRepo := &handlerMockPageRepo{
		findAllFn: func(repository.PageFilter) ([]model.Page, int64, error) {
			return []model.Page{original}, 1, nil
		},
		findByIDFn: func(id uint64) (*model.Page, error) {
			return &original, nil
		},
		findBySlug: func(string) (*model.Page, error) { return nil, gorm.ErrRecordNotFound },
		updateFn: func(page *model.Page) error {
			updatedPinned = page.IsPinned
			return nil
		},
	}

	pageSvc := testPageService(t, mockRepo)
	h := &Handler{svc: &service.Service{Page: pageSvc}}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	items, _, err := pageSvc.List(dto.PageListRequest{})
	if err != nil || len(items) != 1 {
		t.Fatal(items, err)
	}
	c.Request = makePostRequest("/api/v1/admin/pages/5", dto.UpdatePageRequest{
		BaseRevision: items[0].BaseRevision,
		Title:        "Updated Page",
		Slug:         "updated-page",
		IsPinned:     true,
	})
	c.Params = gin.Params{{Key: "id", Value: "5"}}

	h.UpdatePage(c)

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

func TestStage1NoRevision(t *testing.T) {
	row := model.Page{ID: 5, Title: "new", Slug: "title", Content: "<p>new</p>", Status: "published"}
	m := &handlerMockPageRepo{
		findByIDFn: func(id uint64) (*model.Page, error) { copy := row; return &copy, nil },
		updateFn:   func(p *model.Page) error { row = *p; return nil },
	}
	h := &Handler{svc: &service.Service{Page: testPageService(t, m)}}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = makePostRequest("/api/v1/admin/pages/5", map[string]any{"title": "old", "slug": "title", "content": "<p>old</p>", "status": "draft"})
	c.Request.Method = "PUT"
	c.Params = gin.Params{{Key: "id", Value: "5"}}
	h.UpdatePage(c)
	if w.Code != 400 || row.Title != "new" || row.Content != "<p>new</p>" || row.Status != "published" {
		t.Fatalf("status %d, title %s, body %s", w.Code, row.Title, row.Content)
	}
}

// TestPageAuditSourcesContract 验证批次参数、跨页定位和底稿版本未经展示处理改写。
func TestPageAuditSourcesContract(t *testing.T) {
	row := model.Page{
		ID:      5,
		Title:   "原始标题",
		Content: "<p>原始正文</p>",
		Tags:    []string{" 旧标签 ", "旧标签"},
		Status:  "published",
	}
	repo := &handlerMockPageRepo{
		// 不存在的文章由仓储跳过，处理器须保留原始请求顺序。
		findAuditSourcesFn: func(ids []uint64) ([]repository.PageAuditRow, error) {
			if slices.Equal(ids, []uint64{8}) {
				return nil, nil
			}
			if !slices.Equal(ids, []uint64{5, 8, 2}) {
				t.Fatalf("编号顺序发生变化或无效参数进入仓储，收到 %v", ids)
			}
			return []repository.PageAuditRow{{
				Page:     row,
				Position: 21,
			}}, nil
		},
	}
	h := &Handler{
		svc: &service.Service{
			Page: testPageService(t, repo),
		},
	}
	r := gin.New()
	// path 只注册本次查询，权限在路由测试中覆盖。
	const path = "/admin/pages/audit-sources"
	r.GET(path, h.AdminPageAuditSources)
	// request 模拟工作台传入的查询串并检查响应状态。
	request := func(query string, want int) []byte {
		t.Helper()
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path+query, nil))
		if w.Code != want {
			t.Fatalf("查询 %q 返回 %d，预期 %d，响应 %s", query, w.Code, want, w.Body.String())
		}
		return w.Body.Bytes()
	}
	for _, query := range []string{"", "?ids=", "?ids=1,a", "?ids=1,0", "?ids=-1", "?ids=1,,2", "?ids=1" + strings.Repeat(",2", 20)} {
		request(query, http.StatusBadRequest)
	}
	var result struct {
		// Data 是包含底稿和编辑位置的数组。
		Data []dto.PageAuditSource `json:"data"`
	}
	if err := json.Unmarshal(request("?ids=5,8,2", http.StatusOK), &result); err != nil || len(result.Data) != 1 {
		t.Fatal(result, err)
	}
	item := result.Data[0]
	if item.Position != 21 || item.ID != 5 || item.Content != row.Content || !slices.Equal(item.Tags, []string{"旧标签"}) || item.BaseRevision != snapshot.Page(row) {
		t.Fatalf("返回的底稿、排序位置或版本与页面列表不符，收到 %+v", item)
	}
	if err := json.Unmarshal(request("?ids=8", http.StatusOK), &result); err != nil || result.Data == nil || len(result.Data) != 0 {
		t.Fatal("没有已发布记录时应返回空数组", result, err)
	}
}

func TestPageEditAndStatusContract(t *testing.T) {
	row := model.Page{ID: 5, Slug: "news", Title: "新稿", Content: "<p>正文</p>", Status: "published"}
	writes := 0
	repo := &handlerMockPageRepo{
		findAllFn: func(repository.PageFilter) ([]model.Page, int64, error) {
			return []model.Page{row}, 1, nil
		},
		findByIDFn: func(id uint64) (*model.Page, error) {
			if id != row.ID {
				return nil, gorm.ErrRecordNotFound
			}
			return &row, nil
		},
		updateFn: func(p *model.Page) error { row = *p; writes++; return nil },
	}
	h := &Handler{svc: &service.Service{Page: testPageService(t, repo)}}
	r := gin.New()
	r.GET("/pages", h.ListPages)
	r.GET("/admin/pages", h.AdminListPages)
	r.PUT("/admin/pages/:id", h.UpdatePage)
	r.PUT("/admin/pages/:id/seo", h.UpdatePageSEO)
	r.PUT("/admin/pages/:id/status", h.UpdatePageStatus)
	request := func(method, path, body string, want int) []byte {
		t.Helper()
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		if w.Code != want {
			t.Fatalf("%s %s: got %d, want %d, response %s", method, path, w.Code, want, w.Body.String())
		}
		return w.Body.Bytes()
	}
	if strings.Contains(string(request("GET", "/pages", "", 200)), "base_revision") {
		t.Fatal("公开列表不应包含底稿版本")
	}
	var base string
	for _, suffix := range []string{"", "?page=1&per_page=20"} {
		var result struct {
			Data       []dto.AdminPage `json:"data"`
			Pagination *dto.Pagination `json:"pagination"`
		}
		if err := json.Unmarshal(request("GET", "/admin/pages"+suffix, "", 200), &result); err != nil || len(result.Data) != 1 ||
			result.Data[0].ID != 5 || result.Data[0].BaseRevision == "" || (suffix != "") != (result.Pagination != nil) {
			t.Fatal(result, err)
		}
		if base != "" && base != result.Data[0].BaseRevision {
			t.Fatal("全量和分页列表返回版本不同")
		}
		base = result.Data[0].BaseRevision
	}
	const path = "/admin/pages/5/status"
	status := `{"status":"draft","base_revision":"` + base + `"}`
	for _, bad := range []string{
		`{}`, `{"status":"draft"}`, `{"base_revision":"r"}`, `{"status":"draft","base_revision":" "}`,
		`{"status":null,"base_revision":"r"}`, `{"status":"draft","base_revision":null}`,
		`{"status":"hidden","base_revision":"r"}`, `{"status":2,"base_revision":"r"}`,
		`{"Status":"draft","base_revision":"r"}`, `{"status":"draft","status":"published","base_revision":"r"}`,
		strings.TrimSuffix(status, "}") + `,"content":"覆盖正文"}`, status + `{}`,
	} {
		request("PUT", path, bad, 400)
	}
	request("PUT", "/admin/pages/6/status", status, 404)
	request("PUT", "/admin/pages/6", status, 404)
	request("PUT", "/admin/pages/5", `{"base_revision":"stale","title":"旧稿"}`, 409)
	request("PUT", path, `{"status":"published","base_revision":"stale"}`, 409)
	request("PUT", path, strings.Replace(status, "draft", "published", 1), 200)
	if writes != 0 {
		t.Fatal("无效请求或同状态重试修改了数据库")
	}
	request("PUT", path, status, 200)
	request("PUT", path, status, 409)
	if writes != 1 || row.Status != "draft" || row.Title != "新稿" || row.Content != "<p>正文</p>" {
		t.Fatal(writes, row)
	}
	// 单独保存搜索文案必须锁定当前版本，旧稿及漏传的字段都不能覆盖现有内容。
	const seoPath = "/admin/pages/5/seo"
	var latest struct {
		// Data 为后台列表返回的页面及底稿版本。
		Data []dto.AdminPage `json:"data"`
	}
	if err := json.Unmarshal(request("GET", "/admin/pages", "", 200), &latest); err != nil {
		t.Fatal(err)
	}
	fields := `{"base_revision":"` + latest.Data[0].BaseRevision + `",`
	for _, bad := range []string{
		`{"meta_title":"新标题","meta_description":"描述"}`,
		fields + `"meta_title":"新标题"}`,
		fields + `"meta_title":null,"meta_description":"描述"}`,
		fields + `"meta_title":"` + strings.Repeat("字", 129) + `","meta_description":""}`,
		fields + `"meta_title":"","meta_description":"` + strings.Repeat("字", 513) + `"}`,
	} {
		request("PUT", seoPath, bad, 400)
	}
	seo := fields + `"meta_title":"新标题","meta_description":"","content":"不得写入","status":"published"}`
	request("PUT", "/admin/pages/6/seo", seo, 404)
	request("PUT", seoPath, seo, 200)
	request("PUT", seoPath, seo, 409)
	if writes != 2 || row.MetaTitle != "新标题" || row.MetaDescription != "" || row.Status != "draft" || row.Title != "新稿" || row.Content != "<p>正文</p>" {
		t.Fatal(writes, row)
	}
}
