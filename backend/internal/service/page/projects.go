//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  页面关联项目维护
//
//  Date: 2026-12-23
//  Author: mixlinker

package page

import (
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/repository"
	"mygo-immigration/backend/internal/service/internal/option"
)

// ErrInvalidPageProjects 标记资讯关联项目输入无效。
var ErrInvalidPageProjects = repository.ErrInvalidPageProjects

// ListProjects 分页查询资讯已关联或可选的项目。
func (s *Service) ListProjects(pageID uint64, req dto.PageProjectListRequest) ([]dto.AdminPageProject, int64, error) {
	rows, total, err := s.repo.FindNewsProjects(pageID, repository.PageProjectFilter{
		Linked:  req.Linked,
		Name:    req.Name,
		Page:    req.Page,
		PerPage: req.PerPage,
	})
	if err != nil {
		return nil, 0, err
	}
	items := make([]dto.AdminPageProject, len(rows))
	for i := range rows {
		items[i] = dto.AdminPageProject{
			ProjectOption: option.Project(&rows[i]),
			Status:        rows[i].Status,
		}
	}
	return items, total, nil
}

// AddProjects 校验项目编号并按首次出现顺序去重后添加关联。
func (s *Service) AddProjects(pageID uint64, projectIDs []uint64) error {
	if pageID == 0 || len(projectIDs) == 0 {
		return ErrInvalidPageProjects
	}
	seen := make(map[uint64]bool, len(projectIDs))
	ids := make([]uint64, 0, len(projectIDs))
	for _, id := range projectIDs {
		if id == 0 {
			return ErrInvalidPageProjects
		}
		if !seen[id] {
			ids = append(ids, id)
			seen[id] = true
		}
	}
	return s.repo.AddNewsProjects(pageID, ids)
}
