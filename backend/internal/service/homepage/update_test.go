//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  首页区块的更新与校验测试
//
//  Date: 2026-12-23
//  Author: mixlinker

package homepage

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/service/internal/testfixture"
)

func TestStage1HomeBatch(t *testing.T) {
	repo := &testfixture.HomeConfigRepo{Configs: map[string]json.RawMessage{}}
	s := newHomeConfigForTest(repo)
	for _, key := range []string{"site", "ai_policy_settings", "other", "Site", "hero_trust ", "HERO_SLIDES"} {
		err := s.Update(map[string]json.RawMessage{
			"hero_slides": json.RawMessage("[]"),
			key:           json.RawMessage("{}"),
		})
		if !errors.Is(err, ErrInvalidHomeSection) || len(repo.Configs) > 0 {
			t.Fatal(key, err, repo.Configs)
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
		if err := s.Update(sections); !errors.Is(err, ErrInvalidHomeSection) || len(repo.Configs) > 0 {
			t.Fatal(input, err)
		}
	}
}

func TestHomeSaveForms(t *testing.T) {
	repo := &testfixture.HomeConfigRepo{Configs: map[string]json.RawMessage{}}
	s := newHomeConfigForTest(repo)
	s.caseRepo = &testfixture.CaseRepo{FindByIDsFn: func([]uint64) ([]model.Case, error) { return []model.Case{{ID: 1}, {ID: 2}}, nil }}
	s.testimonialRepo = &testfixture.TestimonialRepo{FindByIDsFn: func([]uint64) ([]model.Testimonial, error) { return []model.Testimonial{{ID: 1}, {ID: 2}}, nil }}
	s.projectRepo = &testfixture.ProjectRepo{FindByIDsLightFn: func([]uint64) ([]model.Project, error) {
		return []model.Project{{
			ID:     1,
			Status: 0,
		}, {
			ID:     2,
			Status: 1,
		}}, nil
	}}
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
	if len(repo.Configs) != 7 {
		t.Fatal("未保留其他区块", repo.Configs)
	}
	for key, raw := range repo.Configs {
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
	if err := s.Update(map[string]json.RawMessage{
		"hero_slides":      json.RawMessage("[]"),
		"project_showcase": json.RawMessage(`{"featured_project_ids":[]}`),
	}); err != nil || string(repo.Configs["hero_slides"]) != "[]" || len(repo.Configs) != 7 {
		t.Fatal("无法局部清空", err)
	}
}
