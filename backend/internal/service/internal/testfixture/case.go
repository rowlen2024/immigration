//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  案例仓储测试替身
//
//  Date: 2026-12-23
//  Author: mixlinker

package testfixture

import (
	"time"

	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
)

// CaseRepo 模拟案例仓储，供多个模块的关联行为测试使用。
type CaseRepo struct {
	// FindByIDFn 指定按编号读取详情时的行为。
	FindByIDFn func(id uint64) (*model.Case, error)
	// FindByIDsFn 模拟按已选标识批量读取案例。
	FindByIDsFn func(ids []uint64) ([]model.Case, error)
	// FindBySlugFn 指定按路径读取详情时的行为。
	FindBySlugFn func(slug string) (*model.Case, error)
	// FindAllFn 指定按筛选项读取列表时的行为。
	FindAllFn func(filter repository.CaseFilter) ([]model.Case, int64, error)
	// FindOptionsFn 指定读取选择器选项时的行为。
	FindOptionsFn func(filter repository.CaseFilter) ([]repository.CaseOptionRow, int64, error)
	// CreateFn 指定创建记录时的行为。
	CreateFn func(c *model.Case) error
	// UpdateFn 指定更新记录时的行为。
	UpdateFn func(c *model.Case) error
	// DeleteFn 指定删除记录时的行为。
	DeleteFn func(id uint64) error
	// DeleteByProjectIDFn 指定按项目编号删除关联记录时的行为。
	DeleteByProjectIDFn func(projectID uint64) error
}

// FindByID 模拟按编号读取详情。
func (m *CaseRepo) FindByID(_ *uint64, id uint64) (*model.Case, error) {
	if m.FindByIDFn != nil {
		return m.FindByIDFn(id)
	}
	return nil, nil
}

// FindBySlug 模拟按路径读取详情。
func (m *CaseRepo) FindBySlug(slug string) (*model.Case, error) {
	if m.FindBySlugFn != nil {
		return m.FindBySlugFn(slug)
	}
	return nil, nil
}

// FindAll 模拟按筛选项读取列表。
func (m *CaseRepo) FindAll(filter repository.CaseFilter) ([]model.Case, int64, error) {
	if m.FindAllFn != nil {
		return m.FindAllFn(filter)
	}
	return nil, 0, nil
}

// FindOptions 模拟读取选择器选项。
func (m *CaseRepo) FindOptions(filter repository.CaseFilter) ([]repository.CaseOptionRow, int64, error) {
	if m.FindOptionsFn != nil {
		return m.FindOptionsFn(filter)
	}
	return nil, 0, nil
}

// Create 模拟创建记录。
func (m *CaseRepo) Create(c *model.Case) error {
	if m.CreateFn != nil {
		return m.CreateFn(c)
	}
	return nil
}

// Update 模拟更新记录。
func (m *CaseRepo) Update(_ *uint64, c *model.Case) error {
	if m.UpdateFn != nil {
		return m.UpdateFn(c)
	}
	return nil
}

// Delete 模拟删除记录。
func (m *CaseRepo) Delete(_ *uint64, id uint64) error {
	if m.DeleteFn != nil {
		return m.DeleteFn(id)
	}
	return nil
}

// DeleteByProjectID 模拟按项目编号删除关联记录。
func (m *CaseRepo) DeleteByProjectID(projectID uint64) error {
	if m.DeleteByProjectIDFn != nil {
		return m.DeleteByProjectIDFn(projectID)
	}
	return nil
}

// FindByIDs 返回测试约定的已选案例明细。
func (m *CaseRepo) FindByIDs(ids []uint64, _ bool) ([]model.Case, error) {
	if m.FindByIDsFn != nil {
		return m.FindByIDsFn(ids)
	}
	return nil, nil
}

// FindAllPhotoURLs 模拟查询照片地址。
func (m *CaseRepo) FindAllPhotoURLs() ([]string, error) { return nil, nil }

// FindAllContents 模拟查询正文。
func (m *CaseRepo) FindAllContents() ([]string, error) { return nil, nil }

// Count 模拟统计记录总数。
func (m *CaseRepo) Count() (int64, error) { return 0, nil }

// CountByRange 模拟按时间段统计记录。
func (m *CaseRepo) CountByRange(start, end time.Time) (int64, error) { return 0, nil }
