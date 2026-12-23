//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  页面选择器
//
//  Date: 2026-12-23
//  Author: mixlinker

package page

import (
	"fmt"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/internal/option"
)

// Options 按筛选条件分页返回页面选项。
func (s *Service) Options(req dto.PageOptionRequest) ([]dto.PageOption, int64, error) {
	page, perPage := option.Pagination(req.Page, req.PerPage)
	rows, total, err := s.repo.FindOptions(repository.PageFilter{
		PageType: req.PageType,
		Title:    req.Title,
		Status:   req.Status,
		Page:     page,
		PerPage:  perPage,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list page options: %w", err)
	}

	options := make([]dto.PageOption, len(rows))
	for i, row := range rows {
		options[i] = dto.PageOption{
			ID:    row.ID,
			Slug:  row.Slug,
			Title: row.Title,
		}
	}
	return options, total, nil
}
