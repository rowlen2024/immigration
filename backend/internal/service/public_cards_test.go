package service

import (
	"encoding/json"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
)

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
