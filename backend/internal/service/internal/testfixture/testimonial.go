//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  评价仓储测试替身
//
//  Date: 2026-12-23
//  Author: mixlinker

package testfixture

import (
	"mygo-immigration/backend/internal/model"
	"mygo-immigration/backend/internal/repository"
)

// TestimonialRepo 模拟评价仓储，供多个模块的关联行为测试使用。
type TestimonialRepo struct {
	// FindOptionsFn 指定读取选择器选项时的行为。
	FindOptionsFn func(filter repository.TestimonialFilter) ([]repository.TestimonialOptionRow, int64, error)
	// FindByIDsFn 提供已选评价回显测试所需的批量读取结果。
	FindByIDsFn func(ids []uint64) ([]model.Testimonial, error)
}

// FindByID 模拟按编号读取详情。
func (m *TestimonialRepo) FindByID(projectID, id uint64) (*model.Testimonial, error) {
	return nil, nil
}

// FindByIDs 模拟按编号批量读取记录。
func (m *TestimonialRepo) FindByIDs(ids []uint64) ([]model.Testimonial, error) {
	if m.FindByIDsFn != nil {
		return m.FindByIDsFn(ids)
	}
	return nil, nil
}

// FindAll 模拟按筛选项读取列表。
func (m *TestimonialRepo) FindAll(filter repository.TestimonialFilter) ([]model.Testimonial, int64, error) {
	return nil, 0, nil
}

// FindOptions 模拟读取选择器选项。
func (m *TestimonialRepo) FindOptions(filter repository.TestimonialFilter) ([]repository.TestimonialOptionRow, int64, error) {
	if m.FindOptionsFn != nil {
		return m.FindOptionsFn(filter)
	}
	return nil, 0, nil
}

// Create 模拟创建记录。
func (m *TestimonialRepo) Create(t *model.Testimonial) error {
	return nil
}

// Update 模拟更新记录。
func (m *TestimonialRepo) Update(projectID uint64, t *model.Testimonial) error {
	return nil
}

// Delete 模拟删除记录。
func (m *TestimonialRepo) Delete(projectID, id uint64) error {
	return nil
}

// DeleteByProjectID 模拟按项目编号删除关联记录。
func (m *TestimonialRepo) DeleteByProjectID(projectID uint64) error {
	return nil
}

// FindAllAvatarURLs 模拟查询头像地址。
func (m *TestimonialRepo) FindAllAvatarURLs() ([]string, error) {
	return nil, nil
}
