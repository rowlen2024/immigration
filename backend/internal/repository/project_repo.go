package repository

import (
	"mygo-immigration/backend/internal/model"
	"time"

	"gorm.io/gorm"
)

type ProjectRepo struct {
	db *gorm.DB
}

// 导航、首页和历史线索共用标识查询。保留跨状态读取，由公开服务按 status 过滤。
const projectLinkColumns = "id, name, slug, status"

const projectCardColumns = "projects.id, projects.name, projects.slug, projects.country, projects.flag_emoji, projects.tagline, " +
	"projects.overview_text, projects.investment_amount, projects.processing_period, projects.target_crowd, projects.cover_image, projects.updated_at"

func orderedProjectItems(db *gorm.DB) *gorm.DB {
	return db.Order("sort_order asc, id desc")
}

func withProjectDetails(db *gorm.DB) *gorm.DB {
	sorted := orderedProjectItems
	return db.
		Preload("Requirements", sorted).
		Preload("CostItems", sorted).
		Preload("TimelinePhases", func(db *gorm.DB) *gorm.DB { return db.Order("sort_order asc, id asc") }).
		Preload("Milestones", sorted).
		Preload("FAQs", sorted).
		Preload("Cases", func(db *gorm.DB) *gorm.DB {
			return sorted(db).Select(caseCardColumns + ", investment_amount, processing_period")
		}).
		Preload("Advantages", sorted).
		Preload("News", func(db *gorm.DB) *gorm.DB {
			return sorted(db).Where("pages.status = ?", "published").Select(pageCardColumns)
		}).
		Preload("CompareConfig").
		Preload("Testimonials", sorted)
}

func (r *ProjectRepo) FindByID(id uint64) (*model.Project, error) {
	var project model.Project
	err := r.db.First(&project, id).Error
	if err != nil {
		return nil, err
	}
	return &project, nil
}

// FindBySlug includes drafts for admin slug uniqueness checks.
func (r *ProjectRepo) FindBySlug(slug string) (*model.Project, error) {
	var project model.Project
	if err := r.db.Where("slug = ?", slug).First(&project).Error; err != nil {
		return nil, err
	}
	return &project, nil
}

func (r *ProjectRepo) FindPublishedBySlug(slug string) (*model.Project, error) {
	var project model.Project
	err := withProjectDetails(r.db).
		Where("slug = ? AND status = 1", slug).
		First(&project).Error
	if err != nil {
		return nil, err
	}
	return &project, nil
}

func (r *ProjectRepo) listQuery(filter ProjectFilter) *gorm.DB {
	q := r.db.Model(&model.Project{})
	if filter.Name != "" {
		q = q.Where("name LIKE ?", "%"+filter.Name+"%")
	}
	if filter.Status != "" {
		q = q.Where("status = ?", filter.Status)
	}
	return q
}

func (r *ProjectRepo) FindAll(filter ProjectFilter) ([]model.Project, int64, error) {
	q := r.listQuery(filter)
	if filter.Country != "" {
		q = q.Where("country LIKE ?", "%"+filter.Country+"%")
	}
	if filter.CardsOnly {
		q = q.Select(projectCardColumns + ", projects.created_at")
	}
	return findPinnedList[model.Project](q, filter.Page, filter.PerPage)
}

func (r *ProjectRepo) FindOptions(filter ProjectFilter) ([]ProjectOptionRow, int64, error) {
	q := r.listQuery(filter).Select("id", "slug", "name")
	return findPinnedList[ProjectOptionRow](q, filter.Page, filter.PerPage)
}

// FindBySlugs preloads public comparison columns only. Historical lead lookups
// use the separate, unfiltered FindBySlugsLight query.
func (r *ProjectRepo) FindBySlugs(slugs []string) ([]model.Project, error) {
	var projects []model.Project
	// 匹配 compareFieldBuilders。仅申请条件需要展示明细，流程只统计阶段数。
	err := r.db.Where("slug IN ? AND status = 1", slugs).
		Select(projectLinkColumns+", investment_amount, processing_period, target_crowd, country, "+
			"costs_total, overview_text, tagline, policy_title").
		Preload("Requirements", func(db *gorm.DB) *gorm.DB {
			return orderedProjectItems(db).Select("id", "project_id", "label", "is_required")
		}).
		Preload("TimelinePhases", func(db *gorm.DB) *gorm.DB {
			return db.Select("id", "project_id")
		}).
		Find(&projects).Error
	if err != nil {
		return nil, err
	}
	return projects, nil
}

func (r *ProjectRepo) FindBySlugsLight(slugs []string) ([]model.Project, error) {
	var projects []model.Project
	err := orderedProjectItems(r.db).Select(projectLinkColumns).Where("slug IN ?", slugs).Find(&projects).Error
	return projects, err
}

func (r *ProjectRepo) FindByIDsLight(ids []uint64) ([]model.Project, error) {
	var projects []model.Project
	err := r.db.Select(projectLinkColumns).Where("id IN ?", ids).Find(&projects).Error
	return projects, err
}

// FindFeaturedByIDs 仅首页精选卡片需要封面和简介，保留后台未发布项目的配置。
func (r *ProjectRepo) FindFeaturedByIDs(ids []uint64) ([]model.Project, error) {
	var projects []model.Project
	err := r.db.Select(projectLinkColumns+", tagline, cover_image, overview_text").
		Where("id IN ?", ids).Find(&projects).Error
	return projects, err
}

func (r *ProjectRepo) Create(project *model.Project) error {
	return r.db.Create(project).Error
}

func (r *ProjectRepo) Update(project *model.Project) error {
	return r.UpdateWithCategories(project, nil)
}

func (r *ProjectRepo) Delete(id uint64) error {
	return r.deleteWithCategories(id)
}

func (r *ProjectRepo) Count() (int64, error) {
	return CountByModel[model.Project](r.db)
}

func (r *ProjectRepo) CountByRange(start, end time.Time) (int64, error) {
	return CountByModelRange[model.Project](r.db, start, end)
}

// FindNews returns news pages linked to a project via project_news.
func (r *ProjectRepo) FindNews(projectID uint64) ([]model.Page, error) {
	var news []model.Page
	err := r.db.
		Joins("JOIN project_news ON project_news.page_id = pages.id").
		Where("project_news.project_id = ?", projectID).
		Where("pages.deleted_at IS NULL").
		Order("project_news.created_at DESC").
		Find(&news).Error
	return news, err
}

// AddNews links news pages to a project.
func (r *ProjectRepo) AddNews(projectID uint64, pageIDs []uint64) error {
	for _, pageID := range pageIDs {
		err := r.db.Exec(
			"INSERT IGNORE INTO project_news (project_id, page_id) VALUES (?, ?)",
			projectID, pageID,
		).Error
		if err != nil {
			return err
		}
	}
	return nil
}

// DeleteNewsByProjectID hard-deletes all project_news rows for a project.
func (r *ProjectRepo) DeleteNewsByProjectID(projectID uint64) error {
	return r.db.Unscoped().Where("project_id = ?", projectID).Delete(&model.ProjectNews{}).Error
}

// FindAllCoverImages returns non-empty cover_image values referencing /uploads/ (unscoped).
func (r *ProjectRepo) FindAllCoverImages() ([]string, error) {
	return PluckUploadsByColumn[model.Project](r.db, "cover_image")
}

// RemoveNews unlinks a news page from a project.
func (r *ProjectRepo) RemoveNews(projectID, pageID uint64) error {
	return r.db.Exec(
		"DELETE FROM project_news WHERE project_id = ? AND page_id = ?",
		projectID, pageID,
	).Error
}
