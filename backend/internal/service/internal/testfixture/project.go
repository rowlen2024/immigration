//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  项目仓储测试替身
//
//  Date: 2026-12-23
//  Author: mixlinker

package testfixture

import (
	"errors"
	"time"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
)

// ProjectRepo 模拟项目仓储，供多个模块的关联行为测试使用。
type ProjectRepo struct {
	// FindByIDFn 指定按编号读取详情时的行为。
	FindByIDFn func(id uint64) (*model.Project, error)
	// FindBySlugFn 指定按路径读取详情时的行为。
	FindBySlugFn func(slug string) (*model.Project, error)
	// FindAllFn 指定按筛选项读取列表时的行为。
	FindAllFn func(filter repository.ProjectFilter) ([]model.Project, int64, error)
	// FindOptionsFn 指定读取选择器选项时的行为。
	FindOptionsFn func(filter repository.ProjectFilter) ([]repository.ProjectOptionRow, int64, error)
	// FindBySlugsFn 指定按路径批量读取项目时的行为。
	FindBySlugsFn func(slugs []string) ([]model.Project, error)
	// FindBySlugsLightFn 指定按路径批量读取轻量项目时的行为。
	FindBySlugsLightFn func(slugs []string) ([]model.Project, error)
	// FindByIDsLightFn 指定按编号批量读取轻量项目时的行为。
	FindByIDsLightFn func(ids []uint64) ([]model.Project, error)
	// CreateFn 指定创建记录时的行为。
	CreateFn func(project *model.Project) error
	// UpdateFn 指定更新记录时的行为。
	UpdateFn func(project *model.Project) error
	// UnpublishFn 指定下架项目时的行为。
	UnpublishFn func(id uint64) error
	// DeleteFn 指定删除记录时的行为。
	DeleteFn func(id uint64) error
	// FindNewsFn 指定读取关联资讯时的行为。
	FindNewsFn func(projectID uint64) ([]model.Page, error)
	// AddNewsFn 指定增加资讯关联时的行为。
	AddNewsFn func(projectID uint64, pageIDs []uint64) error
	// RemoveNewsFn 指定解除资讯关联时的行为。
	RemoveNewsFn func(projectID, pageID uint64) error
	// DeleteNewsByProjectIDFn 指定清除项目资讯关联时的行为。
	DeleteNewsByProjectIDFn func(projectID uint64) error
}

// FindByID 模拟按编号读取详情。
func (m *ProjectRepo) FindByID(id uint64) (*model.Project, error) {
	if m.FindByIDFn != nil {
		return m.FindByIDFn(id)
	}
	return nil, errors.New("not found")
}

// FindBySlug 模拟按路径读取详情。
func (m *ProjectRepo) FindBySlug(slug string) (*model.Project, error) {
	if m.FindBySlugFn != nil {
		return m.FindBySlugFn(slug)
	}
	return nil, errors.New("not found")
}

// FindPublishedBySlug 模拟按路径读取已发布项目。
func (m *ProjectRepo) FindPublishedBySlug(slug string) (*model.Project, error) {
	return m.FindBySlug(slug)
}

// FindAll 模拟按筛选项读取列表。
func (m *ProjectRepo) FindAll(filter repository.ProjectFilter) ([]model.Project, int64, error) {
	if m.FindAllFn != nil {
		return m.FindAllFn(filter)
	}
	return nil, 0, nil
}

// FindOptions 模拟读取选择器选项。
func (m *ProjectRepo) FindOptions(filter repository.ProjectFilter) ([]repository.ProjectOptionRow, int64, error) {
	if m.FindOptionsFn != nil {
		return m.FindOptionsFn(filter)
	}
	return nil, 0, nil
}

// FindBySlugs 模拟按路径批量读取项目。
func (m *ProjectRepo) FindBySlugs(slugs []string) ([]model.Project, error) {
	if m.FindBySlugsFn != nil {
		return m.FindBySlugsFn(slugs)
	}
	return nil, nil
}

// Create 模拟创建记录。
func (m *ProjectRepo) Create(project *model.Project) error {
	if m.CreateFn != nil {
		return m.CreateFn(project)
	}
	return nil
}

// Update 模拟更新记录。
func (m *ProjectRepo) Update(project *model.Project) error {
	if m.UpdateFn != nil {
		return m.UpdateFn(project)
	}
	return nil
}

// Unpublish 模拟下架项目。
func (m *ProjectRepo) Unpublish(id uint64) error {
	if m.UnpublishFn != nil {
		return m.UnpublishFn(id)
	}
	return nil
}

// Delete 模拟删除记录。
func (m *ProjectRepo) Delete(id uint64) error {
	if m.DeleteFn != nil {
		return m.DeleteFn(id)
	}
	return nil
}

// FindNews 模拟读取关联资讯。
func (m *ProjectRepo) FindNews(projectID uint64) ([]model.Page, error) {
	if m.FindNewsFn != nil {
		return m.FindNewsFn(projectID)
	}
	return nil, nil
}

// AddNews 模拟增加资讯关联。
func (m *ProjectRepo) AddNews(projectID uint64, pageIDs []uint64) error {
	if m.AddNewsFn != nil {
		return m.AddNewsFn(projectID, pageIDs)
	}
	return nil
}

// RemoveNews 模拟解除资讯关联。
func (m *ProjectRepo) RemoveNews(projectID, pageID uint64) error {
	if m.RemoveNewsFn != nil {
		return m.RemoveNewsFn(projectID, pageID)
	}
	return nil
}

// DeleteNewsByProjectID 模拟清除项目资讯关联。
func (m *ProjectRepo) DeleteNewsByProjectID(projectID uint64) error {
	if m.DeleteNewsByProjectIDFn != nil {
		return m.DeleteNewsByProjectIDFn(projectID)
	}
	return nil
}

// FindBySlugsLight 模拟按路径批量读取轻量项目。
func (m *ProjectRepo) FindBySlugsLight(slugs []string) ([]model.Project, error) {
	if m.FindBySlugsLightFn != nil {
		return m.FindBySlugsLightFn(slugs)
	}
	return nil, nil
}

// FindByIDsLight 模拟按编号批量读取轻量项目。
func (m *ProjectRepo) FindByIDsLight(ids []uint64) ([]model.Project, error) {
	if m.FindByIDsLightFn != nil {
		return m.FindByIDsLightFn(ids)
	}
	return nil, nil
}

// FindFeaturedByIDs 模拟按编号读取精选项目。
func (m *ProjectRepo) FindFeaturedByIDs(ids []uint64) ([]model.Project, error) {
	return m.FindByIDsLight(ids)
}

// FindAllCoverImages 模拟查询封面图片。
func (m *ProjectRepo) FindAllCoverImages() ([]string, error) { return nil, nil }

// Count 模拟统计记录总数。
func (m *ProjectRepo) Count() (int64, error) { return 0, nil }

// CountByRange 模拟按时间段统计记录。
func (m *ProjectRepo) CountByRange(start, end time.Time) (int64, error) { return 0, nil }
