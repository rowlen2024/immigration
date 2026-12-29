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

// projectDetailColumns 在公开卡片之外保留详情旧契约中的正文、展示设置和时间。
const projectDetailColumns = projectCardColumns + ", projects.created_at, investment_value, investment_currency, overview_title, " +
	"policy_title, policy_text, costs_total, costs_note, cta_text, hero_title, hero_desc, hero_gradient, sort_order, is_pinned, status"

// projectItemColumns 包含关联装配、稳定排序及旧响应需要的公共列。
const projectItemColumns = "id, project_id, sort_order, created_at, updated_at"

// publicProjectItems 按原顺序预加载指定的公开子项列。
func publicProjectItems(columns string) func(*gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB {
		return orderedProjectItems(db).Select(columns)
	}
}

// withProjectDetails 为详情主表和各子项分别限定公开列。
func withProjectDetails(db *gorm.DB) *gorm.DB {
	return db.Select(projectDetailColumns).
		Preload("Requirements", publicProjectItems(projectItemColumns+", label, is_required")).
		Preload("CostItems", publicProjectItems(projectItemColumns+", name, amount, amount_value, amount_currency, note")).
		Preload("TimelinePhases", func(db *gorm.DB) *gorm.DB {
			// 同序流程按编号升序，其余子项沿用编号降序。
			return db.Select(projectItemColumns + ", phase_number, phase_name, duration, title, description").Order("sort_order asc, id asc")
		}).
		Preload("Milestones", publicProjectItems(projectItemColumns+", title, description")).
		Preload("FAQs", publicProjectItems(projectItemColumns+", question, answer, is_global")).
		Preload("Cases", publicProjectItems(caseCardColumns+", investment_amount, processing_period")).
		Preload("Advantages", publicProjectItems(projectItemColumns+", icon, icon_type, title, description")).
		Preload("CompareConfig", func(db *gorm.DB) *gorm.DB {
			return db.Select("id, project_id, compare_with, compare_fields, created_at, updated_at")
		}).
		Preload("Testimonials", publicProjectItems(publicTestimonialColumns))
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
	// 单个项目的资讯可直接联表取卡片，避免先读取整行关联表再按文章编号查询。
	err = r.db.Select(pageCardColumns).
		Joins("JOIN project_news ON project_news.page_id = pages.id").
		Where("project_news.project_id = ? AND pages.status = ?", project.ID, "published").
		Order("pages.sort_order asc, pages.id desc").Find(&project.News).Error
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
	if filter.ID != nil {
		q = q.Where("id = ?", *filter.ID)
	}
	if len(filter.Slugs) > 0 {
		// 先利用 slug 索引缩小候选，再按字节排除排序规则视为相同的大小写和尾空格。
		q = q.Where("slug IN ? AND CAST(slug AS BINARY) IN ?", filter.Slugs, filter.Slugs)
	}
	if filter.Keyword != "" {
		q = q.Where("LOCATE(?, name) > 0 OR LOCATE(?, slug) > 0", filter.Keyword, filter.Keyword)
	}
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
