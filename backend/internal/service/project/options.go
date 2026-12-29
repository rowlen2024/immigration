//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  项目选择器
//
//  Date: 2026-12-23
//  Author: mixlinker

package project

import (
	"fmt"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/internal/option"
)

// Options 按筛选条件分页返回项目选项。
func (s *Service) Options(req dto.ProjectOptionRequest, publishedOnly bool) ([]dto.ProjectOption, int64, error) {
	page, perPage := option.Pagination(req.Page, req.PerPage)
	status := ""
	if publishedOnly {
		status = "1"
	}

	rows, total, err := s.deps.Projects.FindOptions(repository.ProjectFilter{
		Name:    req.Name,
		ID:      req.ID,
		Slugs:   req.Slugs,
		Keyword: req.Keyword,
		Status:  status,
		Page:    page,
		PerPage: perPage,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list project options: %w", err)
	}

	options := make([]dto.ProjectOption, len(rows))
	for i, row := range rows {
		options[i] = dto.ProjectOption{
			ID:   row.ID,
			Slug: row.Slug,
			Name: row.Name,
		}
	}
	return options, total, nil
}
