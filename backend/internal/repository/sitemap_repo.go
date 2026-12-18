package repository

import (
	"mygo-immigration/backend/internal/model"

	"gorm.io/gorm"
)

// 沿用公开列表的可见性和排序，不计数、不预加载关联。Model 保留各表的软删除条件。
func sitemapResources(query *gorm.DB) ([]model.SitemapResource, error) {
	rows := make([]model.SitemapResource, 0)
	err := query.Select("slug", "updated_at", "created_at").
		Order(pinnedListOrder).Find(&rows).Error
	return rows, err
}

func (r *ProjectRepo) SitemapResources() ([]model.SitemapResource, error) {
	return sitemapResources(r.db.Model(&model.Project{}).Where("status = 1"))
}

func (r *PageRepo) SitemapResources() ([]model.SitemapResource, error) {
	return sitemapResources(r.db.Model(&model.Page{}).Where("status = ?", "published"))
}

func (r *CaseRepo) SitemapResources() ([]model.SitemapResource, error) {
	return sitemapResources(r.db.Model(&model.Case{}).Where(publicProjectAssociation))
}
