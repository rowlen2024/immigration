//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  项目列表和卡片字段对照
//
//  Date: 2026-12-23
//  Author: mixlinker

package project

import (
	"testing"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/internal/testfixture"
	"mygo-immigration/backend/internal/service/internal/testimage"
)

func TestProjectCardFields(t *testing.T) {
	testimage.Prepare(t, "demo.png", 320, 240)
	project := model.Project{
		CoverImage:   "/uploads/demo.png",
		OverviewText: "fallback",
		PolicyText:   "detail",
	}
	s := newTestProject(t, &testfixture.ProjectRepo{
		FindAllFn: func(f repository.ProjectFilter) ([]model.Project, int64, error) {
			if !f.CardsOnly || f.Status != "1" || f.Page != 2 || f.PerPage != 3 || f.Country != "country" || f.Name != "name" {
				t.Fatalf("incorrect public project filter: %+v", f)
			}
			return []model.Project{project}, 4, nil
		},
	})
	cards, total, err := s.ListPublic(dto.ProjectListRequest{
		PaginationRequest: dto.PaginationRequest{
			Page:    2,
			PerPage: 3,
		},
		Status:  "0",
		Country: "country",
		Name:    "name",
	})
	if err != nil || total != 4 || len(cards) != 1 || cards[0].OverviewText != project.OverviewText {
		t.Fatalf("project cards: %+v, %v", cards, err)
	}
	const fields = "id name slug country flag_emoji tagline overview_text investment_amount processing_period target_crowd cover_image cover_image_variants"
	testfixture.AssertCardFields(t, projectCard(&project), fields)
	testfixture.AssertCardFields(t, cards[0], fields+" created_at updated_at")
}
