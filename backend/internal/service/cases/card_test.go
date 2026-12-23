//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  案例卡片与详情字段对照
//
//  Date: 2026-12-23
//  Author: mixlinker

package cases

import (
	"testing"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/internal/card"
	"mygo-immigration/backend/internal/service/internal/testfixture"
	"mygo-immigration/backend/internal/service/internal/testimage"
)

func TestCaseCardFields(t *testing.T) {
	testimage.Prepare(t, "demo.png", 320, 240)
	c := model.Case{
		PhotoURL: "/uploads/demo.png",
		Content:  "<p>正文</p>",
		Project: &model.Project{
			Name:       "Test",
			PolicyText: "detail",
		},
	}
	s := newTestCase(t, &testfixture.CaseRepo{
		FindBySlugFn: func(string) (*model.Case, error) { return &c, nil },
		FindAllFn: func(f repository.CaseFilter) ([]model.Case, int64, error) {
			if !f.Public {
				t.Fatal("public list must use the visible case projection")
			}
			return []model.Case{c}, 1, nil
		},
	})
	items, total, err := s.ListPublic(dto.CaseListRequest{})
	if err != nil || total != 1 || len(items) != 1 || items[0].Summary != "正文" {
		t.Fatalf("case list: %+v, %v", items, err)
	}
	detail, err := s.GetBySlug("demo")
	if err != nil || detail.Content != c.Content {
		t.Fatalf("case detail: %+v, %v", detail, err)
	}
	const fields = testfixture.CasePreviewFields + " created_at updated_at project"
	testfixture.AssertCardFields(t, items[0], fields+" summary")
	testfixture.AssertCardFields(t, detail, fields+" content investment_amount processing_period")
	testfixture.AssertCardFields(t, detail.Project, "id name slug")
	testfixture.AssertCardFields(t, card.ProjectCases([]model.Case{c})[0], testfixture.CasePreviewFields+" summary investment_amount processing_period")
	testfixture.AssertCardFields(t, publicCase(&model.Case{}), "id slug name country_from photo_url created_at updated_at")
}
