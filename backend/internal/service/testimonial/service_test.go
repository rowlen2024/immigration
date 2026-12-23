//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  客户评价选项与展示字段测试
//
//  Date: 2026-12-23
//  Author: mixlinker

package testimonial

import (
	"testing"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/homepage"
	"mygo-immigration/backend/internal/service/internal/testfixture"
	"mygo-immigration/backend/internal/servicetest"
)

func TestTestimonialService_Options(t *testing.T) {
	repo := &testfixture.TestimonialRepo{
		FindOptionsFn: func(filter repository.TestimonialFilter) ([]repository.TestimonialOptionRow, int64, error) {
			if filter.Nickname != "Li" {
				t.Fatalf("expected nickname filter Li, got %q", filter.Nickname)
			}
			if filter.Page != 3 || filter.PerPage != 30 {
				t.Fatalf("expected pagination 3/30, got %d/%d", filter.Page, filter.PerPage)
			}
			return []repository.TestimonialOptionRow{
				{
					ID:          11,
					Nickname:    "Li",
					ProjectName: "香港投资移民",
				},
			}, 1, nil
		},
	}
	home := homepage.New(&testfixture.HomeConfigRepo{}, &testfixture.ProjectRepo{}, &testfixture.CaseRepo{}, repo, testfixture.HomeVersions{})
	svc := New(repo, home, servicetest.DryRun(t).PublicVersion)

	items, total, err := svc.Options(dto.TestimonialOptionRequest{
		OptionPaginationRequest: dto.OptionPaginationRequest{
			Page:    3,
			PerPage: 30,
		},
		Nickname: "Li",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if total != 1 || len(items) != 1 || items[0].Nickname != "Li" {
		t.Fatalf("unexpected options result: total=%d items=%v", total, items)
	}
	if items[0].ProjectName != "香港投资移民" {
		t.Fatalf("评价选项没有保留关联项目名称: %#v", items[0])
	}
}
