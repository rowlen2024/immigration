//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  页面公开查询、编辑和发布测试
//
//  Date: 2026-12-23
//  Author: mixlinker

package page

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/internal/testfixture"
	"mygo-immigration/backend/internal/service/media"
	"mygo-immigration/backend/internal/service/snapshot"
	"mygo-immigration/backend/internal/servicetest"
)

// newTestPage 组装编辑仓储、无引用的导航仓储及离线版本查询。
func newTestPage(t *testing.T, repo repository.PageEditRepository) *Service {
	t.Helper()
	return New(repo, testfixture.NavigationRepo{}, servicetest.DryRun(t).PublicVersion)
}

func TestPageService_GetRelatedBySlug(t *testing.T) {
	createdAt := time.Date(2026, 7, 12, 10, 0, 0, 0, time.UTC)
	repo := &testfixture.PageRepo{
		FindRelatedBySlugFn: func(slug string, limit int) ([]model.Page, error) {
			if slug != "current-news" || limit != 4 {
				t.Fatalf("unexpected query: slug=%q limit=%d", slug, limit)
			}
			return []model.Page{{
				ID:         2,
				Title:      "Related",
				Slug:       "related",
				CoverImage: "/uploads/related.jpg",
				CreatedAt:  createdAt,
			}}, nil
		},
	}

	items, err := newTestPage(t, repo).GetRelatedBySlug("current-news")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(items) != 1 || items[0].ID != 2 || items[0].Title != "Related" || items[0].CreatedAt != createdAt {
		t.Fatalf("unexpected related pages: %#v", items)
	}
}

func TestPageService_GetRelatedBySlug_Empty(t *testing.T) {
	repo := &testfixture.PageRepo{FindRelatedBySlugFn: func(string, int) ([]model.Page, error) {
		return []model.Page{}, nil
	}}

	items, err := newTestPage(t, repo).GetRelatedBySlug("current-news")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if items == nil || len(items) != 0 {
		t.Fatalf("expected an empty array, got %#v", items)
	}
}

func TestPageService_GetRelatedBySlug_Error(t *testing.T) {
	wantErr := errors.New("query failed")
	repo := &testfixture.PageRepo{FindRelatedBySlugFn: func(string, int) ([]model.Page, error) {
		return nil, wantErr
	}}

	_, err := newTestPage(t, repo).GetRelatedBySlug("current-news")
	if !errors.Is(err, wantErr) {
		t.Fatalf("expected wrapped repository error, got %v", err)
	}
}

func TestPageService_OptionsClampsPerPage(t *testing.T) {
	repo := &testfixture.PageRepo{
		FindOptionsFn: func(filter repository.PageFilter) ([]repository.PageOptionRow, int64, error) {
			if filter.PageType != "news" || filter.Status != "published" || filter.Title != "visa" {
				t.Fatalf("unexpected filter: %#v", filter)
			}
			if filter.Page != 1 || filter.PerPage != 500 {
				t.Fatalf("expected pagination 1/500, got %d/%d", filter.Page, filter.PerPage)
			}
			return []repository.PageOptionRow{{
				ID:    3,
				Slug:  "visa-news",
				Title: "Visa News",
			}}, 1, nil
		},
	}
	svc := newTestPage(t, repo)

	items, total, err := svc.Options(dto.PageOptionRequest{
		OptionPaginationRequest: dto.OptionPaginationRequest{
			Page:    1,
			PerPage: 999,
		},
		PageType: "news",
		Status:   "published",
		Title:    "visa",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if total != 1 || len(items) != 1 || items[0].Slug != "visa-news" {
		t.Fatalf("unexpected options result: total=%d items=%v", total, items)
	}
}

func TestPage_GetBySlug_Success(t *testing.T) {
	expected := &model.Page{
		ID:    1,
		Title: "About Us",
		Slug:  "about",
	}
	repo := &testfixture.PageRepo{
		FindBySlugPublishedFn: func(slug string) (*model.Page, error) {
			if slug == "about" {
				return expected, nil
			}
			return nil, errors.New("not found")
		},
		FindProjectsByPageIDFn: func(pageID uint64) ([]model.PageProject, error) {
			if pageID != 1 {
				t.Fatalf("unexpected page id: %d", pageID)
			}
			return []model.PageProject{{
				ID:   7,
				Name: "Project",
				Slug: "project",
			}}, nil
		},
	}

	svc := newTestPage(t, repo)

	page, err := svc.GetBySlug("about")
	if err != nil {
		t.Fatalf("expected success, got error: %v", err)
	}
	if page.ID != 1 || page.Title != "About Us" {
		t.Errorf("unexpected page: %+v", page)
	}
	if len(page.Projects) != 1 || page.Projects[0].Slug != "project" {
		t.Errorf("unexpected projects: %+v", page.Projects)
	}
}

func TestPage_GetBySlug_EmptySlug(t *testing.T) {
	repo := &testfixture.PageRepo{}
	svc := newTestPage(t, repo)

	_, err := svc.GetBySlug("")
	if err == nil {
		t.Fatal("expected error for empty slug")
	}
}

func TestPage_GetBySlug_NotFound(t *testing.T) {
	repo := &testfixture.PageRepo{
		FindBySlugPublishedFn: func(slug string) (*model.Page, error) {
			return nil, errors.New("not found")
		},
	}

	svc := newTestPage(t, repo)

	_, err := svc.GetBySlug("nonexistent")
	if err == nil {
		t.Fatal("expected error for not found")
	}
}

func TestPage_Search_Success(t *testing.T) {
	samplePages := []model.Page{
		{
			ID:    1,
			Title: "Immigration Guide",
			Slug:  "guide",
		},
		{
			ID:    2,
			Title: "Immigration FAQ",
			Slug:  "faq",
		},
	}

	repo := &testfixture.PageRepo{
		SearchFn: func(keyword string) ([]model.Page, error) {
			return samplePages, nil
		},
	}

	svc := newTestPage(t, repo)

	pages, err := svc.Search("Immigration")
	if err != nil {
		t.Fatalf("expected success, got error: %v", err)
	}
	if len(pages) != 2 {
		t.Errorf("expected 2 pages, got %d", len(pages))
	}
}

func TestPage_Search_EmptyQuery(t *testing.T) {
	repo := &testfixture.PageRepo{}
	svc := newTestPage(t, repo)

	_, err := svc.Search("")
	if err == nil {
		t.Fatal("expected error for empty search query")
	}
}

func TestPage_Create_XSSSanitization(t *testing.T) {
	var savedContent string
	repo := &testfixture.PageRepo{
		CreateFn: func(page *model.Page) error {
			savedContent = page.Content
			page.ID = 1
			return nil
		},
	}

	svc := newTestPage(t, repo)

	xssContent := `<p>Hello</p><script>alert("xss")</script><b>World</b>`
	page, err := svc.Create(&dto.CreatePageRequest{
		Title:   "Test",
		Slug:    "test",
		Content: xssContent,
	})
	if err != nil {
		t.Fatalf("expected success, got error: %v", err)
	}

	if strings.Contains(savedContent, "<script>") {
		t.Errorf("expected script tag to be sanitized, got: %s", savedContent)
	}
	if !strings.Contains(savedContent, "<p>") {
		t.Errorf("expected <p> tag to be preserved, got: %s", savedContent)
	}
	if page.ID != 1 {
		t.Errorf("expected ID 1, got %d", page.ID)
	}
}

func TestPage_Create_MapsWritableFields(t *testing.T) {
	projectID := uint64(7)
	var saved model.Page
	repo := &testfixture.PageRepo{CreateFn: func(page *model.Page) error {
		saved = *page
		return nil
	}}

	_, err := newTestPage(t, repo).Create(&dto.CreatePageRequest{
		ProjectID:       &projectID,
		Title:           "测试页面",
		Slug:            "test-page",
		Content:         "<p>正文</p>",
		CoverImage:      "/uploads/cover.png",
		Tags:            []string{" 移民 ", "投资"},
		MetaTitle:       "SEO 标题",
		MetaDescription: "SEO 描述",
		Template:        "landing",
		PageType:        "news",
		Status:          "published",
		SortOrder:       8,
		IsPinned:        true,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if saved.ProjectID == nil || *saved.ProjectID != projectID {
		t.Fatalf("unexpected project ID: %v", saved.ProjectID)
	}
	if saved.Title != "测试页面" || saved.Slug != "test-page" || saved.Content != "<p>正文</p>" {
		t.Fatalf("unexpected page content fields: %#v", saved)
	}
	if saved.CoverImage != "/uploads/cover.png" || saved.MetaTitle != "SEO 标题" || saved.MetaDescription != "SEO 描述" {
		t.Fatalf("unexpected page metadata fields: %#v", saved)
	}
	if saved.Template != "landing" || saved.PageType != "news" || saved.Status != "published" {
		t.Fatalf("unexpected page type fields: %#v", saved)
	}
	if saved.SortOrder != 8 || !saved.IsPinned {
		t.Fatalf("unexpected page ordering fields: %#v", saved)
	}
	if len(saved.Tags) != 2 || saved.Tags[0] != "移民" || saved.Tags[1] != "投资" {
		t.Fatalf("unexpected normalized tags: %#v", saved.Tags)
	}
	if saved.ID != 0 || !saved.CreatedAt.IsZero() || !saved.UpdatedAt.IsZero() {
		t.Fatalf("expected server-managed fields to remain zero: %#v", saved)
	}
}

func TestPage_Create_NormalizesTags(t *testing.T) {
	var savedTags []string
	repo := &testfixture.PageRepo{CreateFn: func(page *model.Page) error {
		savedTags = append([]string(nil), page.Tags...)
		return nil
	}}

	_, err := newTestPage(t, repo).Create(&dto.CreatePageRequest{
		Title: "Test",
		Slug:  "test",
		Tags:  []string{" visa ", "", "visa", "investment"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(savedTags) != 2 || savedTags[0] != "visa" || savedTags[1] != "investment" {
		t.Fatalf("unexpected normalized tags: %#v", savedTags)
	}
}

func TestPage_Create_RejectsMoreThanTenTags(t *testing.T) {
	tags := make([]string, 11)
	for i := range tags {
		tags[i] = fmt.Sprintf("tag-%d", i)
	}

	_, err := newTestPage(t, &testfixture.PageRepo{}).Create(&dto.CreatePageRequest{
		Title: "Test",
		Slug:  "test",
		Tags:  tags,
	})
	if err == nil || !strings.Contains(err.Error(), "cannot exceed 10") {
		t.Fatalf("expected tag limit error, got %v", err)
	}
}

func TestPage_Create_RejectsTagLongerThanFiftyCharacters(t *testing.T) {
	_, err := newTestPage(t, &testfixture.PageRepo{}).Create(&dto.CreatePageRequest{
		Title: "Test",
		Slug:  "test",
		Tags:  []string{strings.Repeat("签", 51)},
	})
	if err == nil || !strings.Contains(err.Error(), "cannot exceed 50") {
		t.Fatalf("expected tag length error, got %v", err)
	}
}

func TestPage_Create_NilPage(t *testing.T) {
	repo := &testfixture.PageRepo{}
	svc := newTestPage(t, repo)

	_, err := svc.Create(nil)
	if err == nil {
		t.Fatal("expected error for nil page")
	}
}

func TestPage_Create_MissingTitle(t *testing.T) {
	repo := &testfixture.PageRepo{}
	svc := newTestPage(t, repo)

	_, err := svc.Create(&dto.CreatePageRequest{Slug: "test-slug"})
	if err == nil {
		t.Fatal("expected error for missing title")
	}
}

func TestPage_Create_MissingSlug(t *testing.T) {
	repo := &testfixture.PageRepo{}
	svc := newTestPage(t, repo)

	_, err := svc.Create(&dto.CreatePageRequest{Title: "Test Title"})
	if err == nil {
		t.Fatal("expected error for missing slug")
	}
}

func TestPage_Update_Success(t *testing.T) {
	var savedContent string
	var savedPinned bool
	var savedTags []string
	repo := &testfixture.PageRepo{
		FindByIDFn: func(id uint64) (*model.Page, error) {
			return &model.Page{
				ID:      id,
				Slug:    "existing",
				Title:   "Old",
				Content: "",
			}, nil
		},
		UpdateFn: func(page *model.Page) error {
			savedContent = page.Content
			savedPinned = page.IsPinned
			savedTags = append([]string(nil), page.Tags...)
			return nil
		},
	}

	svc := newTestPage(t, repo)

	base, _ := repo.FindByID(1)
	page, err := svc.Update(1, dto.UpdatePageRequest{
		BaseRevision: snapshot.Page(*base),
		Title:        "Updated",
		Slug:         "updated",
		Content:      "<p>Safe</p><script>bad</script>",
		Tags:         []string{" visa ", "visa"},
		IsPinned:     true,
	})
	if err != nil {
		t.Fatalf("expected success, got error: %v", err)
	}
	if page.ID != 1 {
		t.Errorf("expected ID 1, got %d", page.ID)
	}
	if strings.Contains(savedContent, "<script>") {
		t.Errorf("expected script tag to be sanitized in update, got: %s", savedContent)
	}
	if !savedPinned || !page.IsPinned {
		t.Error("expected update service to persist is_pinned")
	}
	if len(savedTags) != 1 || savedTags[0] != "visa" {
		t.Fatalf("unexpected saved tags: %#v", savedTags)
	}
}

func TestPage_Update_RejectsMoreThanTenTags(t *testing.T) {
	tags := make([]string, 11)
	for i := range tags {
		tags[i] = fmt.Sprintf("tag-%d", i)
	}
	repo := &testfixture.PageRepo{FindByIDFn: func(id uint64) (*model.Page, error) {
		return &model.Page{
			ID:   id,
			Slug: "existing",
		}, nil
	}}

	base, _ := repo.FindByID(1)
	_, err := newTestPage(t, repo).Update(1, dto.UpdatePageRequest{
		BaseRevision: snapshot.Page(*base),
		Slug:         "existing",
		Tags:         tags,
	})
	if err == nil || !strings.Contains(err.Error(), "cannot exceed 10") {
		t.Fatalf("expected tag limit error, got %v", err)
	}
}

func TestPage_Update_RejectsTagLongerThanFiftyCharacters(t *testing.T) {
	repo := &testfixture.PageRepo{FindByIDFn: func(id uint64) (*model.Page, error) {
		return &model.Page{
			ID:   id,
			Slug: "existing",
		}, nil
	}}

	base, _ := repo.FindByID(1)
	_, err := newTestPage(t, repo).Update(1, dto.UpdatePageRequest{
		BaseRevision: snapshot.Page(*base),
		Slug:         "existing",
		Tags:         []string{strings.Repeat("签", 51)},
	})
	if err == nil || !strings.Contains(err.Error(), "cannot exceed 50") {
		t.Fatalf("expected tag length error, got %v", err)
	}
}

func TestPage_Update_NilPage(t *testing.T) {
	repo := &testfixture.PageRepo{}
	svc := newTestPage(t, repo)

	_, err := svc.Update(1, dto.UpdatePageRequest{})
	if err == nil {
		t.Fatal("expected error for nil page in update")
	}
}

func TestPage_Update_ZeroID(t *testing.T) {
	repo := &testfixture.PageRepo{}
	svc := newTestPage(t, repo)

	_, err := svc.Update(0, dto.UpdatePageRequest{
		Title:   "T",
		Slug:    "s",
		Content: "c",
	})
	if err == nil {
		t.Fatal("expected error for zero id")
	}
}

func TestPage_Update_RepoError(t *testing.T) {
	want := errors.New("db error")
	repo := &testfixture.PageRepo{
		FindByIDFn: func(id uint64) (*model.Page, error) {
			return &model.Page{
				ID:   id,
				Slug: "s",
			}, nil
		},
		UpdateFn: func(page *model.Page) error {
			return want
		},
	}

	svc := newTestPage(t, repo)

	base, _ := repo.FindByID(1)
	_, err := svc.Update(1, dto.UpdatePageRequest{
		BaseRevision: snapshot.Page(*base),
		Title:        "T",
		Slug:         "s",
		Content:      "c",
	})
	if !errors.Is(err, want) {
		t.Fatal("expected error from repo")
	}
}

func TestPage_List_Success(t *testing.T) {
	samplePages := []model.Page{
		{
			ID:    1,
			Title: "Page A",
			Slug:  "page-a",
		},
		{
			ID:    2,
			Title: "Page B",
			Slug:  "page-b",
		},
		{
			ID:    3,
			Title: "Page C",
			Slug:  "page-c",
		},
	}

	repo := &testfixture.PageRepo{
		FindAllFn: func(filter repository.PageFilter) ([]model.Page, int64, error) {
			return samplePages, 3, nil
		},
	}

	svc := newTestPage(t, repo)

	pages, _, err := svc.List(dto.PageListRequest{Status: "published"})
	if err != nil {
		t.Fatalf("expected success, got error: %v", err)
	}
	if len(pages) != 3 {
		t.Errorf("expected 3 pages, got %d", len(pages))
	}
}

func TestPage_List_Empty(t *testing.T) {
	repo := &testfixture.PageRepo{
		FindAllFn: func(filter repository.PageFilter) ([]model.Page, int64, error) {
			return []model.Page{}, 0, nil
		},
	}

	svc := newTestPage(t, repo)

	pages, _, err := svc.List(dto.PageListRequest{Status: "published"})
	if err != nil {
		t.Fatalf("expected success, got error: %v", err)
	}
	if len(pages) != 0 {
		t.Errorf("expected 0 pages, got %d", len(pages))
	}
}

func TestPage_List_Error(t *testing.T) {
	repo := &testfixture.PageRepo{
		FindAllFn: func(filter repository.PageFilter) ([]model.Page, int64, error) {
			return nil, 0, errors.New("db error")
		},
	}

	svc := newTestPage(t, repo)

	_, _, err := svc.List(dto.PageListRequest{Status: "published"})
	if err == nil {
		t.Fatal("expected error from repo")
	}
}

func TestPage_List_Paginated(t *testing.T) {
	samplePages := []model.Page{
		{
			ID:    1,
			Title: "Page A",
			Slug:  "page-a",
		},
		{
			ID:    2,
			Title: "Page B",
			Slug:  "page-b",
		},
	}

	repo := &testfixture.PageRepo{
		FindAllFn: func(filter repository.PageFilter) ([]model.Page, int64, error) {
			return samplePages, 4, nil
		},
	}

	svc := newTestPage(t, repo)

	pages, total, err := svc.List(dto.PageListRequest{
		PaginationRequest: dto.PaginationRequest{
			Page:    1,
			PerPage: 2,
		},
	})
	if err != nil {
		t.Fatalf("expected success, got error: %v", err)
	}
	if total != 4 {
		t.Errorf("expected total 4, got %d", total)
	}
	if len(pages) != 2 {
		t.Errorf("expected 2 pages, got %d", len(pages))
	}
}

func TestPage_List_Filtered(t *testing.T) {
	repo := &testfixture.PageRepo{
		FindAllFn: func(filter repository.PageFilter) ([]model.Page, int64, error) {
			if filter.PageType != "news" {
				t.Errorf("expected page_type 'news', got '%s'", filter.PageType)
			}
			if filter.Title != "test" {
				t.Errorf("expected title 'test', got '%s'", filter.Title)
			}
			return []model.Page{}, 0, nil
		},
	}

	svc := newTestPage(t, repo)

	_, _, err := svc.List(dto.PageListRequest{
		PageType: "news",
		Title:    "test",
		Status:   "published",
	})
	if err != nil {
		t.Fatalf("expected success, got error: %v", err)
	}
}

func TestPage_Delete_Success(t *testing.T) {
	deleted := false
	repo := &testfixture.PageRepo{
		DeleteFn: func(id uint64) error {
			deleted = true
			return nil
		},
	}

	svc := newTestPage(t, repo)

	err := svc.Delete(5)
	if err != nil {
		t.Fatalf("expected success, got error: %v", err)
	}
	if !deleted {
		t.Error("expected Delete to be called on repo")
	}
}

func TestPage_Delete_ZeroID(t *testing.T) {
	repo := &testfixture.PageRepo{}
	svc := newTestPage(t, repo)

	err := svc.Delete(0)
	if err == nil {
		t.Fatal("expected error for zero id")
	}
}

func TestPage_Delete_RepoError(t *testing.T) {
	repo := &testfixture.PageRepo{
		DeleteFn: func(id uint64) error {
			return errors.New("db error")
		},
	}

	svc := newTestPage(t, repo)

	err := svc.Delete(1)
	if err == nil {
		t.Fatal("expected error from repo")
	}
}

func TestPage_Create_RepoError(t *testing.T) {
	repo := &testfixture.PageRepo{
		CreateFn: func(page *model.Page) error {
			return errors.New("db error")
		},
	}

	svc := newTestPage(t, repo)

	_, err := svc.Create(&dto.CreatePageRequest{
		Title:   "Test",
		Slug:    "test",
		Content: "content",
	})
	if err == nil {
		t.Fatal("expected error from repo")
	}
}

func TestPage_Search_Error(t *testing.T) {
	repo := &testfixture.PageRepo{
		SearchFn: func(keyword string) ([]model.Page, error) {
			return nil, errors.New("search error")
		},
	}

	svc := newTestPage(t, repo)

	_, err := svc.Search("query")
	if err == nil {
		t.Fatal("expected error from repo")
	}
}

// TestPagePublication 检查新建、整稿编辑和单独发布都不能生成空白详情。
func TestPagePublication(t *testing.T) {
	base := model.Page{
		ID:     1,
		Title:  "标题",
		Slug:   "article",
		Status: "draft",
	}
	repo := &testfixture.PageRepo{
		FindByIDFn: func(uint64) (*model.Page, error) { return &base, nil },
	}
	svc := newTestPage(t, repo)
	if _, err := svc.Create(&dto.CreatePageRequest{
		Title:  base.Title,
		Slug:   base.Slug,
		Status: "PUBLISHED",
	}); !errors.Is(err, ErrPageInput) {
		t.Fatalf("非契约发布状态未被拒绝 %v", err)
	}
	for _, content := range []string{"", "<p><br>&nbsp;</p>", "<img alt='无地址'>", "<script>被过滤</script>", "<p>正常正文</p>"} {
		base.Content = media.SanitizeRichText(content)
		base.Template = "default"
		if content == "<p>正常正文</p>" {
			base.Template = "v2"
		}
		req := dto.UpdatePageRequest{
			BaseRevision: snapshot.Page(base),
			Title:        base.Title,
			Slug:         base.Slug,
			Content:      content,
			Template:     base.Template,
			Status:       "published",
		}
		if _, err := svc.Create((*dto.CreatePageRequest)(&req)); !errors.Is(err, ErrPageInput) {
			t.Fatalf("新建并发布 %q 返回 %v", content, err)
		}
		if _, err := svc.Update(base.ID, req); !errors.Is(err, ErrPageInput) {
			t.Fatalf("整稿发布 %q 返回 %v", content, err)
		}
		if err := svc.UpdateStatus(base.ID, dto.UpdatePageStatusRequest{
			BaseRevision: req.BaseRevision,
			Status:       "published",
		}); !errors.Is(err, ErrPageInput) {
			t.Fatalf("状态发布 %q 返回 %v", content, err)
		}
		req.Status = "draft"
		if _, err := svc.Update(base.ID, req); err != nil {
			t.Fatalf("暂存草稿 %q 返回 %v", content, err)
		}
	}
	for _, content := range []string{"<p>正文</p>", "<img src='/a.jpg'>", "<video><source src='/a.mp4'></video>", "<iframe src='https://example.com'></iframe>"} {
		if _, err := svc.Create(&dto.CreatePageRequest{
			Title:    base.Title,
			Slug:     base.Slug,
			Content:  content,
			Template: "fullwidth",
			Status:   "published",
		}); err != nil {
			t.Fatalf("有效正文 %q 发布失败 %v", content, err)
		}
	}
}
