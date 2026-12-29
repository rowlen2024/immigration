package repository

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"mygo-immigration/backend/internal/model"
)

type PageRepo struct {
	db *gorm.DB
}

const pageCardColumns = "pages.id, pages.title, pages.slug, pages.cover_image, pages.created_at"

// 文章独立发布。旧字段 project_id 只在项目仍公开时返回，不影响后台配置。
func publicPages(db *gorm.DB) *gorm.DB {
	return db.Where("pages.status = ?", "published").Select(`pages.id,
		(SELECT p.id FROM projects p WHERE p.id = pages.project_id AND p.status = 1 AND p.deleted_at IS NULL) AS project_id,
		pages.title, pages.slug, pages.content, pages.cover_image, pages.tags, pages.meta_title,
		pages.meta_description, pages.template, pages.page_type, pages.status, pages.sort_order,
		pages.is_pinned, pages.created_at, pages.updated_at`)
}

func (r *PageRepo) FindByID(id uint64) (*model.Page, error) {
	var page model.Page
	err := r.db.First(&page, id).Error
	if err != nil {
		return nil, err
	}
	return &page, nil
}

func (r *PageRepo) FindBySlug(slug string) (*model.Page, error) {
	var page model.Page
	err := r.db.Where("slug = ?", slug).First(&page).Error
	if err != nil {
		return nil, err
	}
	return &page, nil
}

func (r *PageRepo) listQuery(filter PageFilter) *gorm.DB {
	q := r.db.Model(&model.Page{})
	if filter.PageType != "" {
		q = q.Where("page_type = ?", filter.PageType)
	}
	if filter.Title != "" {
		q = q.Where("title LIKE ?", "%"+filter.Title+"%")
	}
	if filter.Status != "" {
		q = q.Where("status = ?", filter.Status)
	}
	return q
}

func (r *PageRepo) FindAll(filter PageFilter) ([]model.Page, int64, error) {
	q := r.listQuery(filter)
	if filter.Public {
		q = publicPages(q)
	}
	return findPinnedList[model.Page](q, filter.Page, filter.PerPage)
}

// PageAuditRow 记录 SEO 工作台当前页的文章及其在已发布列表中的位置。
type PageAuditRow struct {
	// Page 用于计算与后台页面列表相同的完整底稿版本。
	model.Page
	// Position 从 1 开始，包含排在该文之前的所有已发布文章。
	Position int64
}

// FindAuditSources 按工作台选定的编号顺序读取文章，未发布或已删除的记录不会进入排名。
func (r *PageRepo) FindAuditSources(ids []uint64) ([]PageAuditRow, error) {
	// 在按编号筛选前计算位置，否则得到的只是这批文章之间的相对次序。排序不携带正文。
	positions := r.listQuery(PageFilter{Status: "published"}).
		Select("id, ROW_NUMBER() OVER (ORDER BY " + pinnedListOrder + ") AS position")
	var rows []PageAuditRow
	err := r.db.Model(&model.Page{}).Select("pages.*, ranked.position").
		Joins("JOIN (?) AS ranked ON ranked.id = pages.id", positions).
		Where("pages.id IN ?", ids).
		Order(clause.OrderBy{
			Expression: clause.Expr{
				SQL:                "FIELD(pages.id, ?)",
				Vars:               []any{ids},
				WithoutParentheses: true,
			},
		}).Find(&rows).Error
	return rows, err
}

func (r *PageRepo) FindOptions(filter PageFilter) ([]PageOptionRow, int64, error) {
	q := r.listQuery(filter).Select("id", "slug", "title")
	return findPinnedList[PageOptionRow](q, filter.Page, filter.PerPage)
}

func (r *PageRepo) FindBySlugPublished(slug string) (*model.Page, error) {
	var page model.Page
	err := publicPages(r.db).Where("slug = ?", slug).First(&page).Error
	if err != nil {
		return nil, err
	}
	return &page, nil
}

func (r *PageRepo) FindProjectsByPageID(pageID uint64) ([]model.PageProject, error) {
	var projects []model.PageProject
	err := r.db.Model(&model.Project{}).
		Select("projects.id, projects.name, projects.slug").
		Joins("JOIN project_news ON project_news.project_id = projects.id").
		Where("project_news.page_id = ? AND projects.status = 1", pageID).
		Order("projects.id asc").
		Find(&projects).Error
	if err != nil {
		return nil, err
	}
	return projects, nil
}

func (r *PageRepo) FindRelatedBySlug(slug string, limit int) ([]model.Page, error) {
	news := r.db.Model(&model.Page{}).Where("pages.status = ? AND pages.page_type = ?", "published", "news").
		Session(&gorm.Session{})
	var current model.Page
	if err := news.Select("id", "tags").Where("slug = ?", slug).First(&current).Error; err != nil {
		return nil, err
	}
	if limit <= 0 {
		return []model.Page{}, nil
	}

	projectIDs := r.db.Model(&model.ProjectNews{}).
		Select("project_id").
		Where("page_id = ?", current.ID)

	pages := make([]model.Page, 0, limit)
	const newestFirst = "pages.is_pinned desc, pages.created_at desc, pages.id desc"
	// MySQL 要求 DISTINCT 的排序字段也出现在选择列表中。
	err := news.Distinct(pageCardColumns+", pages.is_pinned").
		Joins("JOIN project_news ON project_news.page_id = pages.id").
		Joins("JOIN projects ON projects.id = project_news.project_id AND projects.status = 1 AND projects.deleted_at IS NULL").
		Where("project_news.project_id IN (?)", projectIDs).
		Where("pages.id <> ?", current.ID).
		Order(newestFirst).
		Limit(limit).
		Find(&pages).Error
	if err != nil {
		return nil, err
	}

	excludedIDs := []uint64{current.ID}
	for _, page := range pages {
		excludedIDs = append(excludedIDs, page.ID)
	}

	if len(pages) < limit && len(current.Tags) > 0 {
		var tagged []model.Page
		err = news.Select(pageCardColumns).
			Joins("JOIN JSON_TABLE(pages.tags, '$[*]' COLUMNS(tag VARCHAR(255) PATH '$')) AS page_tags").
			Where("pages.id NOT IN ?", excludedIDs).
			Where("BINARY page_tags.tag IN ?", current.Tags).
			Group("pages.id").
			Order("COUNT(DISTINCT page_tags.tag) desc").Order(newestFirst).
			Limit(limit - len(pages)).
			Find(&tagged).Error
		if err != nil {
			return nil, err
		}
		pages = append(pages, tagged...)
		for _, page := range tagged {
			excludedIDs = append(excludedIDs, page.ID)
		}
	}

	if len(pages) < limit {
		var fallback []model.Page
		err = news.Select(pageCardColumns).
			Where("pages.id NOT IN ?", excludedIDs).
			Order(newestFirst).
			Limit(limit - len(pages)).
			Find(&fallback).Error
		if err != nil {
			return nil, err
		}
		pages = append(pages, fallback...)
	}
	return pages, nil
}

func (r *PageRepo) Create(page *model.Page) error {
	return r.db.Create(page).Error
}

func (r *PageRepo) withLockedPage(id uint64, work func(*gorm.DB, *model.Page) error) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		var page model.Page
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&page, id).Error; err != nil {
			return err
		}
		return work(tx, &page)
	})
}

func (r *PageRepo) UpdateStatus(id uint64, status string, check func(model.Page) error) error {
	return r.withLockedPage(id, func(tx *gorm.DB, page *model.Page) error {
		if err := check(*page); err != nil {
			return err
		}
		if page.Status == status {
			return nil
		}
		return tx.Model(page).Update("status", status).Error
	})
}

func (r *PageRepo) Edit(id uint64, change PageChange) (*model.Page, error) {
	var saved *model.Page
	err := r.withLockedPage(id, func(tx *gorm.DB, page *model.Page) error {
		prior := *page
		if err := change(page, &PageRepo{db: tx}, &NavRepo{db: tx}); err != nil {
			return err
		}
		if err := tx.Omit("created_at").Save(page).Error; err != nil {
			return err
		}
		saved = page
		sameBody := prior.Title == page.Title && prior.PageType == page.PageType && prior.Content == page.Content
		if sameBody && prior.MetaTitle == page.MetaTitle && prior.MetaDescription == page.MetaDescription {
			return nil
		}
		// 有效旧稿的第一次改动可能是正文或 SEO。仅在锁内确认原稿仍与审核记录精确一致时补录原正文摘要。
		// 恢复已审原稿时清除变动标记。缺少正文依据的已失效旧记录及重建标记仍待复核。
		return tx.Model(&model.PagePolicyRef{}).Where("page_id=?", page.ID).Updates(map[string]any{
			"body_digest": gorm.Expr("CASE WHEN stale=0 AND body_digest='' AND CAST(saved_digest AS BINARY)=? THEN ? ELSE body_digest END", fmt.Sprintf("%x", prior.ReviewDigest()), fmt.Sprintf("%x", prior.BodyDigest())),
			"stale":       gorm.Expr("CAST(saved_digest AS BINARY)<>? OR CAST(body_digest AS BINARY)<>?", fmt.Sprintf("%x", page.ReviewDigest()), fmt.Sprintf("%x", page.BodyDigest())),
		}).Error
	})
	if err != nil {
		return nil, err
	}
	return saved, nil
}

func (r *PageRepo) Delete(id uint64) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Unscoped().Delete(&model.Page{}, id).Error; err != nil {
			return err
		}
		return tx.Where("page_id=?", id).Delete(&model.PagePolicyRef{}).Error
	})
}

func (r *PageRepo) Count() (int64, error) {
	return CountByModel[model.Page](r.db)
}

func (r *PageRepo) CountByRange(start, end time.Time) (int64, error) {
	return CountByModelRange[model.Page](r.db, start, end)
}

func (r *PageRepo) FindAllCoverImages() ([]string, error) {
	return PluckUploadsByColumn[model.Page](r.db, "cover_image")
}

func (r *PageRepo) FindAllContents() ([]string, error) {
	return PluckUploadsByColumn[model.Page](r.db, "content")
}

func (r *PageRepo) Search(keyword string) ([]model.Page, error) {
	var pages []model.Page
	err := r.db.Select(pageCardColumns).Where("pages.status = ?", "published").
		Where("title LIKE ? OR content LIKE ?", "%"+keyword+"%", "%"+keyword+"%").
		Order("sort_order asc, id desc").
		Find(&pages).Error
	if err != nil {
		return nil, err
	}
	return pages, nil
}

// WritingPage 按编辑版本读取页面，采用 SEO 建议时可在保存事务中加锁。
func (r *PageRepo) WritingPage(ctx context.Context, id uint64, lock bool) (model.Page, error) {
	var p model.Page
	q := r.db.WithContext(ctx)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := q.First(&p, id).Error
	return p, err
}
