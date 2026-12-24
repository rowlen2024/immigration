//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  页面仓储测试替身
//
//  Date: 2026-12-23
//  Author: mixlinker

package testfixture

import (
	"errors"
	"time"

	"gorm.io/gorm"
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
)

// PageRepo 模拟页面仓储，供多个模块的关联行为测试使用。
type PageRepo struct {
	// FindByIDFn 指定按编号读取详情时的行为。
	FindByIDFn func(id uint64) (*model.Page, error)
	// FindBySlugFn 指定按路径读取详情时的行为。
	FindBySlugFn func(slug string) (*model.Page, error)
	// FindAllFn 指定按筛选项读取列表时的行为。
	FindAllFn func(filter repository.PageFilter) ([]model.Page, int64, error)
	// FindOptionsFn 指定读取选择器选项时的行为。
	FindOptionsFn func(filter repository.PageFilter) ([]repository.PageOptionRow, int64, error)
	// FindBySlugPublishedFn 指定按路径读取已发布页面时的行为。
	FindBySlugPublishedFn func(slug string) (*model.Page, error)
	// FindProjectsByPageIDFn 指定按页面编号查询项目时的行为。
	FindProjectsByPageIDFn func(pageID uint64) ([]model.PageProject, error)
	// FindRelatedBySlugFn 指定按路径查询关联页面时的行为。
	FindRelatedBySlugFn func(slug string, limit int) ([]model.Page, error)
	// CreateFn 指定创建记录时的行为。
	CreateFn func(page *model.Page) error
	// UpdateFn 指定更新记录时的行为。
	UpdateFn func(page *model.Page) error
	// DeleteFn 指定删除记录时的行为。
	DeleteFn func(id uint64) error
	// SearchFn 指定按关键词搜索页面时的行为。
	SearchFn func(keyword string) ([]model.Page, error)
}

// FindByID 模拟按编号读取详情。
func (m *PageRepo) FindByID(id uint64) (*model.Page, error) {
	if m.FindByIDFn != nil {
		return m.FindByIDFn(id)
	}
	return nil, errors.New("not found")
}

// FindBySlug 模拟按路径读取详情。
func (m *PageRepo) FindBySlug(slug string) (*model.Page, error) {
	if m.FindBySlugFn != nil {
		return m.FindBySlugFn(slug)
	}
	return nil, gorm.ErrRecordNotFound
}

// FindAll 模拟按筛选项读取列表。
func (m *PageRepo) FindAll(filter repository.PageFilter) ([]model.Page, int64, error) {
	if m.FindAllFn != nil {
		return m.FindAllFn(filter)
	}
	return nil, 0, nil
}

// FindOptions 模拟读取选择器选项。
func (m *PageRepo) FindOptions(filter repository.PageFilter) ([]repository.PageOptionRow, int64, error) {
	if m.FindOptionsFn != nil {
		return m.FindOptionsFn(filter)
	}
	return nil, 0, nil
}

// FindAuditSources 现有页面单元测试不应触发跨页定位。
func (m *PageRepo) FindAuditSources([]uint64) ([]repository.PageAuditRow, error) {
	panic("未预期的待复查文章查询")
}

// FindBySlugPublished 模拟按路径读取已发布页面。
func (m *PageRepo) FindBySlugPublished(slug string) (*model.Page, error) {
	if m.FindBySlugPublishedFn != nil {
		return m.FindBySlugPublishedFn(slug)
	}
	return nil, errors.New("not found")
}

// FindRelatedBySlug 模拟按路径查询关联页面。
func (m *PageRepo) FindRelatedBySlug(slug string, limit int) ([]model.Page, error) {
	if m.FindRelatedBySlugFn != nil {
		return m.FindRelatedBySlugFn(slug, limit)
	}
	return nil, nil
}

// FindProjectsByPageID 模拟按页面编号查询项目。
func (m *PageRepo) FindProjectsByPageID(pageID uint64) ([]model.PageProject, error) {
	if m.FindProjectsByPageIDFn != nil {
		return m.FindProjectsByPageIDFn(pageID)
	}
	return nil, nil
}

// FindNewsProjects 模拟读取资讯关联的项目。
func (m *PageRepo) FindNewsProjects(uint64, repository.PageProjectFilter) ([]model.Project, int64, error) {
	return nil, 0, nil
}

// AddNewsProjects 模拟添加资讯与项目的关联。
func (m *PageRepo) AddNewsProjects(uint64, []uint64) error { return nil }

// Create 模拟创建记录。
func (m *PageRepo) Create(page *model.Page) error {
	if m.CreateFn != nil {
		return m.CreateFn(page)
	}
	return nil
}

// save 模拟保存页面副本。
func (m *PageRepo) save(page *model.Page) error {
	if m.UpdateFn != nil {
		return m.UpdateFn(page)
	}
	return nil
}

// Edit 模拟按变更回调修改页面副本。
func (m *PageRepo) Edit(id uint64, change repository.PageChange) (*model.Page, error) {
	page, err := m.FindByID(id)
	if err != nil {
		return nil, err
	}
	next := *page
	if err := change(&next, m, NavigationRepo{}); err != nil {
		return nil, err
	}
	return &next, m.save(&next)
}

// UpdateStatus 模拟校验并变更页面状态。
func (m *PageRepo) UpdateStatus(id uint64, status string, check func(model.Page) error) error {
	page, err := m.FindByID(id)
	if err != nil {
		return err
	}
	if err := check(*page); err != nil || status == page.Status {
		return err
	}
	next := *page
	next.Status = status
	return m.save(&next)
}

// Delete 模拟删除记录。
func (m *PageRepo) Delete(id uint64) error {
	if m.DeleteFn != nil {
		return m.DeleteFn(id)
	}
	return nil
}

// Search 模拟按关键词搜索页面。
func (m *PageRepo) Search(keyword string) ([]model.Page, error) {
	if m.SearchFn != nil {
		return m.SearchFn(keyword)
	}
	return nil, nil
}

// FindAllCoverImages 模拟查询封面图片。
func (m *PageRepo) FindAllCoverImages() ([]string, error) { return nil, nil }

// FindAllContents 模拟查询正文。
func (m *PageRepo) FindAllContents() ([]string, error) { return nil, nil }

// Count 模拟统计记录总数。
func (m *PageRepo) Count() (int64, error) { return 0, nil }

// CountByRange 模拟按时间段统计记录。
func (m *PageRepo) CountByRange(start, end time.Time) (int64, error) { return 0, nil }
