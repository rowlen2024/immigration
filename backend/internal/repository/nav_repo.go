package repository

import (
	"mygo-immigration/backend/internal/model"

	"gorm.io/gorm"
)

type NavRepo struct {
	db *gorm.DB
}

func (r *PublicVersionRepo) NavigationVersion(position string) (PublicVersion, error) {
	return r.VersionFromQuery(`
		SELECT CAST(MAX(GREATEST(n.updated_at, COALESCE(c.updated_at, n.updated_at))) AS DATETIME(6)) AS updated_at,
		       COUNT(*) AS count
		FROM navigations AS n
		LEFT JOIN project_categories AS c ON c.id = n.category_id AND n.link_type = 'category'
		WHERE n.deleted_at IS NULL AND n.status = 1 AND n.display_position IN (?, 'both')
		  AND (n.link_type <> 'project' OR EXISTS (
		    SELECT 1 FROM projects p WHERE p.id = n.project_id AND p.status = 1 AND p.deleted_at IS NULL
		  ))`, position)
}

func (r *NavRepo) FindAll() ([]model.Navigation, error) {
	var items []model.Navigation
	err := r.db.Where("deleted_at IS NULL").Order("sort_order asc, id asc").Find(&items).Error
	return items, err
}

func (r *NavRepo) FindAllActive() ([]model.Navigation, error) {
	var items []model.Navigation
	err := r.db.Where("status = 1 AND deleted_at IS NULL").Order("sort_order asc, id asc").Find(&items).Error
	return items, err
}

func (r *NavRepo) FindAllActiveByPosition(position string) ([]model.Navigation, error) {
	var items []model.Navigation
	// 批量解析页面地址，沿用 GORM 的软删除过滤，避免逐条加载正文。
	err := r.db.Where("status = 1 AND display_position IN ?", []string{position, "both"}).
		Preload("Page", func(db *gorm.DB) *gorm.DB { return db.Select("id", "slug") }).
		Order("sort_order asc, id asc").
		Find(&items).Error
	return items, err
}

func (r *NavRepo) FindByID(id uint64) (*model.Navigation, error) {
	var item model.Navigation
	err := r.db.Where("id = ? AND deleted_at IS NULL", id).First(&item).Error
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func (r *NavRepo) Create(nav *model.Navigation) error {
	return r.db.Create(nav).Error
}

func (r *NavRepo) Update(nav *model.Navigation) error {
	return r.db.Omit("created_at").Save(nav).Error
}

func (r *NavRepo) Delete(id uint64) error {
	return r.db.Unscoped().Delete(&model.Navigation{}, id).Error
}

func (r *NavRepo) HasChildren(parentID uint64) (bool, error) {
	var count int64
	err := r.db.Model(&model.Navigation{}).
		Where("parent_id = ? AND deleted_at IS NULL", parentID).
		Count(&count).Error
	return count > 0, err
}

func (r *NavRepo) FindByParentID(parentID uint64) ([]model.Navigation, error) {
	var items []model.Navigation
	err := r.db.Unscoped().Where("parent_id = ? AND deleted_at IS NULL", parentID).
		Order("sort_order asc, id asc").
		Find(&items).Error
	return items, err
}

func (r *NavRepo) CountByProjectID(projectID uint64) (int64, error) {
	var count int64
	err := r.db.Model(&model.Navigation{}).
		Where("project_id = ? AND deleted_at IS NULL", projectID).
		Count(&count).Error
	return count, err
}

func (r *NavRepo) CountByPageID(pageID uint64) (int64, error) {
	var count int64
	err := r.db.Model(&model.Navigation{}).
		Where("page_id = ? AND deleted_at IS NULL", pageID).
		Count(&count).Error
	return count, err
}
