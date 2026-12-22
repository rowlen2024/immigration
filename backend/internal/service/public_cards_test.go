package service

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/snapshot"
)

// TestPagePublicFields 固定公开列表、详情、关联卡片、预览和后台的字段及展示差异。
func TestPagePublicFields(t *testing.T) {
	prepareImage(t, "cover.png", 320, 240)
	project := model.PageProject{
		ID:   8,
		Name: "关联项目",
		Slug: "project",
	}
	page := model.Page{
		ID:              12,
		ProjectID:       &project.ID,
		Title:           "新政",
		Slug:            "news/test",
		Content:         `<img src="/uploads/cover.png">`,
		CoverImage:      "/uploads/cover.png",
		Tags:            []string{" 政策 ", "政策", "资讯"},
		MetaTitle:       "政策标题",
		MetaDescription: "政策说明",
		Template:        "default",
		PageType:        "news",
		Status:          "published",
		SortOrder:       15,
		IsPinned:        true,
		CreatedAt:       time.Unix(100, 0).UTC(),
		UpdatedAt:       time.Unix(200, 0).UTC(),
	}
	var filter repository.PageFilter
	repo := &mockPageRepo{
		findAllFn: func(f repository.PageFilter) ([]model.Page, int64, error) {
			filter = f
			return []model.Page{page}, 1, nil
		},
		findBySlugPublishedFn: func(string) (*model.Page, error) { return &page, nil },
		findBySlugFn:          func(string) (*model.Page, error) { return &page, nil },
		findProjectsByPageIDFn: func(uint64) ([]model.PageProject, error) {
			return []model.PageProject{project}, nil
		},
	}
	s := NewPageService(repo, categoryNavFixture{})
	// fields 固定旧版列表和详情的必返字段，避免随存储模型扩列。
	const fields = "id project_id title slug content cover_image tags meta_title meta_description template page_type status sort_order is_pinned created_at updated_at"
	// 逐字节对照原模型响应，覆盖空值、内容和时间序列化。
	check := func(got any, want model.Page, keys string) {
		t.Helper()
		assertCardFields(t, got, keys)
		actual, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		expected, err := json.Marshal(want)
		if err != nil || !bytes.Equal(actual, expected) {
			t.Fatalf("响应不符，实际 %s，期望 %s，错误 %v", actual, expected, err)
		}
	}
	list, total, err := s.ListPublic()
	if err != nil || total != 1 || len(list) != 1 {
		t.Fatal(list, total, err)
	}
	if filter != (repository.PageFilter{Public: true}) {
		t.Fatalf("公开列表应全量读取已发布文章，实际筛选为 %+v", filter)
	}
	want := page
	want.Tags = []string{"政策", "资讯"}
	want.CoverImageVariants = ResolveImageVariants(page.CoverImage, UploadContextPageCover)
	check(list[0], want, fields+" cover_image_variants")
	admin, _, err := s.List(dto.PageListRequest{})
	if err != nil || len(admin) != 1 || admin[0].BaseRevision != snapshot.Page(page) || admin[0].Content != page.Content {
		t.Fatal(admin, err)
	}
	if filter.Public {
		t.Fatal("后台列表不应使用公开筛选")
	}
	assertCardFields(t, admin[0], fields+" cover_image_variants base_revision")
	assertCardFields(t, relatedPageCards([]model.Page{page})[0], "id title slug cover_image created_at cover_image_variants")
	detail, err := s.GetBySlug(page.Slug)
	if err != nil || len(detail.Projects) != 1 {
		t.Fatal(detail, err)
	}
	assertCardFields(t, detail.Projects[0], "id name slug")
	want.Content = displayRichText(page.Content)
	want.Projects = []model.PageProject{project}
	check(detail, want, fields+" cover_image_variants projects")
	preview, err := s.GetBySlugPreview(page.Slug)
	if err != nil {
		t.Fatal(err)
	}
	want.Projects = nil
	want.CoverImageVariants = nil
	check(preview, want, fields)
	page.ProjectID, page.CoverImage, page.Tags = nil, "", nil
	repo.findProjectsByPageIDFn = func(uint64) ([]model.PageProject, error) { return []model.PageProject{}, nil }
	empty, err := s.GetBySlug(page.Slug)
	if err != nil {
		t.Fatal(err)
	}
	want.ProjectID, want.CoverImage, want.Tags = nil, "", []string{}
	check(empty, want, fields)
}

func assertCardFields(t *testing.T, item any, fields string) {
	t.Helper()
	raw, err := json.Marshal(item)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	for _, key := range strings.Fields(fields) {
		if _, ok := got[key]; !ok {
			t.Errorf("missing %q in %s", key, raw)
		}
		delete(got, key)
	}
	if len(got) != 0 {
		t.Errorf("unexpected fields %v in %s", got, raw)
	}
}

func TestProjectCardFields(t *testing.T) {
	prepareImage(t, "demo.png", 320, 240)
	project := model.Project{CoverImage: "/uploads/demo.png", OverviewText: "fallback", PolicyText: "detail"}
	s := NewProjectService(&mockProjectRepo{
		findAllFn: func(f repository.ProjectFilter) ([]model.Project, int64, error) {
			if !f.CardsOnly || f.Status != "1" || f.Page != 2 || f.PerPage != 3 || f.Country != "country" || f.Name != "name" {
				t.Fatalf("incorrect public project filter: %+v", f)
			}
			return []model.Project{project}, 4, nil
		},
	}, nil)
	cards, total, err := s.ListPublic(dto.ProjectListRequest{
		PaginationRequest: dto.PaginationRequest{Page: 2, PerPage: 3}, Status: "0", Country: "country", Name: "name",
	})
	if err != nil || total != 4 || len(cards) != 1 || cards[0].OverviewText != project.OverviewText {
		t.Fatalf("project cards: %+v, %v", cards, err)
	}
	const fields = "id name slug country flag_emoji tagline overview_text investment_amount processing_period target_crowd cover_image cover_image_variants"
	assertCardFields(t, projectCard(&project), fields)
	assertCardFields(t, cards[0], fields+" created_at updated_at")
}

func TestCaseSummary(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"", ""},
		{"   <img src='ignore.jpg'><br>   ", ""},
		{"\t收获  2 < 3\n", "收获 2 < 3"},
		{"<p>一<b>家</b>&nbsp;&amp; &#x4e8c;</p><p>成功<br>获批</p>", "一家 & 二 成功 获批"},
		{"<script>ignore</script><style>ignore</style><i>ok</i>", "ok"},
		{"<p title='" + strings.Repeat("a", 1000) + "'>正文</p>", "正文"},
		{strings.Repeat("🎉", 81), strings.Repeat("🎉", 80)},
	} {
		if got := caseSummary(tc.input); got != tc.want {
			t.Errorf("summary = %q, want %q", got, tc.want)
		}
	}
}

const casePreviewFields = "id slug name country_from photo_url photo_variants"

func TestCaseCardFields(t *testing.T) {
	prepareImage(t, "demo.png", 320, 240)
	c := model.Case{PhotoURL: "/uploads/demo.png", Content: "<p>正文</p>", Project: &model.Project{Name: "Test", PolicyText: "detail"}}
	s := NewCaseService(&mockCaseRepo{
		findBySlugFn: func(string) (*model.Case, error) { return &c, nil },
		findAllFn: func(f repository.CaseFilter) ([]model.Case, int64, error) {
			if !f.Public {
				t.Fatal("public list must use the visible case projection")
			}
			return []model.Case{c}, 1, nil
		},
	}, nil)
	items, total, err := s.ListPublic(dto.CaseListRequest{})
	if err != nil || total != 1 || len(items) != 1 || items[0].Summary != "正文" {
		t.Fatalf("case list: %+v, %v", items, err)
	}
	detail, err := s.GetBySlug("demo")
	if err != nil || detail.Content != c.Content {
		t.Fatalf("case detail: %+v, %v", detail, err)
	}
	const fields = casePreviewFields + " created_at updated_at project"
	assertCardFields(t, items[0], fields+" summary")
	assertCardFields(t, detail, fields+" content investment_amount processing_period")
	assertCardFields(t, detail.Project, "id name slug")
	assertCardFields(t, projectCaseCards([]model.Case{c})[0], casePreviewFields+" summary investment_amount processing_period")
	assertCardFields(t, publicCase(&model.Case{}), "id slug name country_from photo_url created_at updated_at")
}
