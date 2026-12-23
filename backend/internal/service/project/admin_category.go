//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  后台项目与类目关联
//
//  Date: 2026-12-23
//  Author: mixlinker

package project

import (
	"mygo-immigration/backend/internal/dto"
	"mygo-immigration/backend/internal/model"
)

// CategoryWriter 负责带类目关联的项目写入。
type CategoryWriter interface {
	// CreateWithCategories 在一个事务中保存项目与初始类目。
	CreateWithCategories(project *model.Project, categoryIDs []uint64, requestedStatus *int8) error
	// UpdateWithCategories 在同一事务中更新项目与类目关联。
	UpdateWithCategories(project *model.Project, categoryIDs []uint64) error
}

// AdminRows 把项目列表与后台类目、地区标识组装成响应。
func (s *Service) AdminRows(projects []model.Project) ([]dto.AdminProject, error) {
	rows := make([]dto.AdminProject, len(projects))
	ids := make([]uint64, len(projects))
	rowIndex := make(map[uint64]int, len(projects))
	for i, project := range projects {
		rows[i] = dto.AdminProject{
			Project:     project,
			RegionID:    project.RegionID,
			CategoryIDs: []uint64{},
			Categories:  []dto.ProjectCategoryOption{},
		}
		ids[i] = project.ID
		rowIndex[project.ID] = i
	}
	if len(ids) == 0 {
		return rows, nil
	}

	assignments, err := s.deps.Categories(ids)
	if err != nil {
		return nil, err
	}
	for _, item := range assignments {
		row := &rows[rowIndex[item.ProjectID]]
		row.CategoryIDs = append(row.CategoryIDs, item.ID)
		row.Categories = append(row.Categories, dto.ProjectCategoryOption{
			ID:     item.ID,
			Name:   item.Name,
			Slug:   item.Slug,
			Status: item.Status,
		})
	}
	return rows, nil
}
