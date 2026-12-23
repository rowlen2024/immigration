//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  案例选择器
//
//  Date: 2026-12-23
//  Author: mixlinker

package cases

import (
	"fmt"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/internal/option"
)

// Options 按筛选条件分页返回案例选项。
func (s *Service) Options(req dto.CaseOptionRequest) ([]dto.CaseOption, int64, error) {
	page, perPage := option.Pagination(req.Page, req.PerPage)
	rows, total, err := s.repo.FindOptions(repository.CaseFilter{
		ProjectID: req.ProjectID,
		Name:      req.Name,
		Page:      page,
		PerPage:   perPage,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list case options: %w", err)
	}

	options := make([]dto.CaseOption, len(rows))
	for i, row := range rows {
		options[i] = dto.CaseOption{
			ID:   row.ID,
			Name: row.Name,
		}
	}
	return options, total, nil
}
