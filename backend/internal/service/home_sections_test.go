package service

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/model"
)

func TestStage1HomeBatch(t *testing.T) {
	repo := &mockHomeConfigRepo{configs: map[string]json.RawMessage{}}
	s := &HomeConfigService{repo: repo}
	for _, key := range []string{"site", "ai_policy_settings", "other", "Site", "hero_trust ", "HERO_SLIDES"} {
		err := s.Update(map[string]json.RawMessage{"hero_slides": json.RawMessage("[]"), key: json.RawMessage("{}")})
		if !errors.Is(err, ErrInvalidHomeSection) || len(repo.configs) > 0 {
			t.Fatal(key, err, repo.configs)
		}
	}
	for _, input := range []string{
		`{}`, `null`, `{"hero_slides":[null]}`, `{"hero_trust":null}`, `{"hero_slides":[{"image":1}]}`,
		`{"advantage_items":[],"advantage_section":[]}`, `{"advantage_items":[{"bad":1}]}`,
		`{"hero_trust":[{"number":3}]}`, `{"project_showcase":{"featured_project_ids":[0]}}`,
		`{"case_showcase":{"featured_case_ids":[1,1]}}`, `{"case_showcase":{"featured_case_ids":null}}`,
		`{"testimonial_showcase":{"featured_testimonial_ids":[1,-1]}}`, `{"testimonial_showcase":{}}`,
	} {
		var sections map[string]json.RawMessage
		if err := json.Unmarshal([]byte(input), &sections); err != nil {
			t.Fatal(err)
		}
		if err := s.Update(sections); !errors.Is(err, ErrInvalidHomeSection) || len(repo.configs) > 0 {
			t.Fatal(input, err)
		}
	}
}

func TestHomeSaveForms(t *testing.T) {
	repo := &mockHomeConfigRepo{configs: map[string]json.RawMessage{}}
	s := &HomeConfigService{
		repo:            repo,
		caseRepo:        &mockCaseRepo{findByIDsFn: func([]uint64) ([]model.Case, error) { return []model.Case{{ID: 1}, {ID: 2}}, nil }},
		testimonialRepo: &mockTestimonialRepo{findByIDsFn: func([]uint64) ([]model.Testimonial, error) { return []model.Testimonial{{ID: 1}, {ID: 2}}, nil }},
		projectRepo: &mockProjectRepo{findByIDsLightFn: func([]uint64) ([]model.Project, error) {
			return []model.Project{{ID: 1, Status: 0}, {ID: 2, Status: 1}}, nil
		}},
	}
	for _, input := range []string{
		`{"hero_slides":[{"project_slug":"example","image":"","image_variants":{"small":{}}}]}`,
		`{"advantage_items":[{"icon":"legacy","title":"card"}],"advantage_section":{"section_title":"intro","image_variants":{"small":{}}}}`,
		`{"hero_trust":[{"number":"10+","label":"years"}]}`,
		`{"project_showcase":{"featured_project_ids":[2,1],"featured_projects":[{}],"featured_slugs":[]}}`,
		`{"case_showcase":{"featured_case_ids":[2,1],"featured_cases":[{}]}}`,
		`{"testimonial_showcase":{"featured_testimonial_ids":[2,1],"featured_testimonials":[{}]}}`,
	} {
		var sections map[string]json.RawMessage
		if err := json.Unmarshal([]byte(input), &sections); err != nil {
			t.Fatal(err)
		}
		if err := s.Update(sections); err != nil {
			t.Fatal(input, err)
		}
	}
	if len(repo.configs) != 7 {
		t.Fatal("未保留其他区块", repo.configs)
	}
	for key, raw := range repo.configs {
		if strings.Contains(string(raw), "image_variants") {
			t.Fatal(key, string(raw))
		}
		if strings.HasSuffix(key, "_showcase") {
			kind := strings.TrimSuffix(key, "_showcase")
			if string(raw) != `{"featured_`+kind+`_ids":[2,1]}` {
				t.Fatal("展示明细泄入配置或顺序丢失", string(raw))
			}
		}
	}
	if err := s.Update(map[string]json.RawMessage{"hero_slides": json.RawMessage("[]"), "project_showcase": json.RawMessage(`{"featured_project_ids":[]}`)}); err != nil || string(repo.configs["hero_slides"]) != "[]" || len(repo.configs) != 7 {
		t.Fatal("无法局部清空", err)
	}
}

type failedSiteRead struct{ *mockHomeConfigRepo }

// SiteSettings 模拟新表的读取故障。
func (*failedSiteRead) SiteSettings() (*model.SiteSettings, error) {
	return nil, errors.New("read failed")
}

func TestStage1SiteRead(t *testing.T) {
	repo := &failedSiteRead{&mockHomeConfigRepo{configs: map[string]json.RawMessage{}}}
	s := &HomeConfigService{repo: repo}
	if v, err := s.GetSiteConfig(); err == nil || v != nil {
		t.Fatal("read failure returned settings")
	}
	if err := s.UpdateSiteConfig(DefaultSiteConfig(), 42); err == nil || len(repo.configs) > 0 {
		t.Fatal("read failure created settings")
	}
}

func TestStage1SiteConflict(t *testing.T) {
	repo := &mockHomeConfigRepo{configs: map[string]json.RawMessage{"site": json.RawMessage(`{"site_name":"initial"}`)}}
	s := &HomeConfigService{repo: repo}
	a, err := s.GetSiteConfig()
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.GetSiteConfig()
	if err != nil {
		t.Fatal(err)
	}
	a.SiteName = "new"
	if err := s.UpdateSiteConfig(a, 41); err != nil {
		t.Fatal(err)
	}
	b.ContactEmail = "b@example.com"
	if err := s.UpdateSiteConfig(b, 42); !errors.Is(err, ErrSiteConflict) {
		t.Fatal(err)
	}
	if v, err := s.GetSiteConfig(); err != nil || v.SiteName != "new" || v.ContactEmail != "" || v.Revision != 1 {
		t.Fatal("stale write", v, err)
	}
}
