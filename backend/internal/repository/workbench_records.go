//  Copyright (c) 2014-2026 Mixlinker Networks Inc. All rights reserved.
//  深圳市智物联网络有限公司 版权所有
//
//  按工作台选中的编号合并读取已发布底稿
//
//  Date: 2026-12-29
//  Author: mixlinker

package repository

import (
	"context"

	"gorm.io/gorm"
	"mygo-immigration/backend/internal/model"
)

// categoryHasProjects 让全站检查和按需取稿使用同一公开成员范围。
const categoryHasProjects = `EXISTS (SELECT 1 FROM project_category_memberships m
	JOIN projects p ON p.id = m.project_id AND p.status = 1 AND p.deleted_at IS NULL
	WHERE m.category_id = project_categories.id)`

// WorkbenchCategory 将影响收录的成员状态与类目底稿一起读取。
type WorkbenchCategory struct {
	// ProjectCategory 是编辑器需要的完整类目。
	model.ProjectCategory `gorm:"embedded"`
	// HasProjects 表示存在公开项目。
	HasProjects bool
}

// WorkbenchRecords 在同一快照中按表合并查询，跳过未选中的类型。
func (r *Repository) WorkbenchRecords(ctx context.Context, pages, categories []uint64) ([]model.Page, []WorkbenchCategory, error) {
	var articles []model.Page
	var groups []WorkbenchCategory
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if len(pages) > 0 {
			err := tx.Where("id IN ? AND page_type IN ('default','news') AND status = 'published'", pages).Find(&articles).Error
			if err != nil {
				return err
			}
		}
		if len(categories) > 0 {
			return tx.Model(&model.ProjectCategory{}).Select("project_categories.*, "+categoryHasProjects+" AS has_projects").
				Where("id IN ? AND status = ?", categories, model.ProjectCategoryPublished).Find(&groups).Error
		}
		return nil
	})
	return articles, groups, err
}
