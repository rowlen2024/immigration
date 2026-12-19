package repository

import (
	"errors"
	"slices"

	"mygo-immigration/backend/internal/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrInvalidPageProjects = errors.New("所选项目无效或已删除，请刷新后重试")

func requireNewsPage(db *gorm.DB, pageID uint64) error {
	return db.Select("id").Where("page_type = ?", "news").First(&model.Page{}, pageID).Error
}

// 后台可查看草稿项目。官网继续使用 FindProjectsByPageID 限定已发布项目。
func (r *PageRepo) FindNewsProjects(pageID uint64, filter PageProjectFilter) ([]model.Project, int64, error) {
	if err := requireNewsPage(r.db, pageID); err != nil {
		return nil, 0, err
	}
	linked := r.db.Model(&model.ProjectNews{}).Select("project_id").Where("page_id = ?", pageID)
	q := r.db.Model(&model.Project{}).Select(projectLinkColumns)
	if filter.Linked {
		q = q.Where("id IN (?)", linked)
	} else {
		q = q.Where("id NOT IN (?)", linked)
	}
	if filter.Name != "" {
		q = q.Where("name LIKE ?", "%"+filter.Name+"%")
	}
	return findPinnedList[model.Project](q, filter.Page, filter.PerPage)
}

func (r *PageRepo) AddNewsProjects(pageID uint64, projectIDs []uint64) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		// 同一条新闻的批量写入串行执行，避免校验后被改成普通页面或删除。
		if err := requireNewsPage(tx.Clauses(clause.Locking{Strength: "UPDATE"}), pageID); err != nil {
			return err
		}
		// 分块限制 SQL 占位符数量，所有批次同一事务，任何失效项目都使整批回滚。
		for batch := range slices.Chunk(projectIDs, 1000) {
			var ids []uint64
			err := tx.Model(&model.Project{}).Clauses(clause.Locking{Strength: "SHARE"}).
				Where("id IN ?", batch).Order("id").Pluck("id", &ids).Error
			if err != nil {
				return err
			}
			if len(ids) != len(batch) {
				return ErrInvalidPageProjects
			}
			links := make([]model.ProjectNews, len(ids))
			for i, id := range ids {
				links[i] = model.ProjectNews{PageID: pageID, ProjectID: id}
			}
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&links).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
