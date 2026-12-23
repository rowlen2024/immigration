//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  评价选择器
//
//  Date: 2026-12-23
//  Author: mixlinker

package testimonial

import (
	"fmt"

	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/internal/option"
)

// Options 按筛选条件分页返回评价选项。
func (s *Service) Options(req dto.TestimonialOptionRequest) ([]dto.TestimonialOption, int64, error) {
	page, perPage := option.Pagination(req.Page, req.PerPage)
	rows, total, err := s.repo.FindOptions(repository.TestimonialFilter{
		Nickname: req.Nickname,
		Page:     page,
		PerPage:  perPage,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list testimonial options: %w", err)
	}

	options := make([]dto.TestimonialOption, len(rows))
	for i, row := range rows {
		options[i] = dto.TestimonialOption{
			ID:          row.ID,
			Nickname:    row.Nickname,
			ProjectName: row.ProjectName,
		}
	}
	return options, total, nil
}
