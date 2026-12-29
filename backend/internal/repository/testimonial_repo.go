package repository

import (
	"mygo-immigration/backend/internal/model"

	"gorm.io/gorm"
)

// publicTestimonialColumns 供公开列表和项目详情共用，头像变体由服务层生成。
const publicTestimonialColumns = projectItemColumns + ", avatar_url, nickname, rating, content"

type TestimonialRepo struct {
	db *gorm.DB
}

// FindByID 读取指定项目下待编辑的评价。
func (r *TestimonialRepo) FindByID(projectID, id uint64) (*model.Testimonial, error) {
	var t model.Testimonial
	err := r.db.Where("project_id = ?", projectID).First(&t, id).Error
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (r *TestimonialRepo) FindByIDs(ids []uint64) ([]model.Testimonial, error) {
	var items []model.Testimonial
	err := r.db.Where("id IN ?", ids).Find(&items).Error
	if err != nil {
		return nil, err
	}
	return items, nil
}

func (r *TestimonialRepo) FindAll(filter TestimonialFilter) ([]model.Testimonial, int64, error) {
	var items []model.Testimonial
	var total int64

	q := r.db.Model(&model.Testimonial{})
	if filter.Public {
		q = q.Where(publicProjectAssociation).Select(publicTestimonialColumns)
	}
	if filter.ProjectID != nil {
		q = q.Where("project_id = ?", *filter.ProjectID)
	}
	if filter.Nickname != "" {
		q = q.Where("nickname LIKE ?", "%"+filter.Nickname+"%")
	}
	if filter.Rating != nil {
		q = q.Where("rating = ?", *filter.Rating)
	}

	if err := q.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	q = q.Order("sort_order asc, id asc")
	if filter.Page > 0 && filter.PerPage > 0 {
		offset := (filter.Page - 1) * filter.PerPage
		q = q.Offset(offset).Limit(filter.PerPage)
	}

	if err := q.Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *TestimonialRepo) FindOptions(filter TestimonialFilter) ([]TestimonialOptionRow, int64, error) {
	var items []TestimonialOptionRow
	var total int64

	q := r.db.Model(&model.Testimonial{})
	if filter.ProjectID != nil {
		q = q.Where("project_id = ?", *filter.ProjectID)
	}
	if filter.Nickname != "" {
		q = q.Where("nickname LIKE ?", "%"+filter.Nickname+"%")
	}
	if filter.Rating != nil {
		q = q.Where("rating = ?", *filter.Rating)
	}

	if err := q.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// 评价允许不关联项目，因此使用左连接保留这类选项。
	q = q.Joins("LEFT JOIN projects ON projects.id = testimonials.project_id AND projects.deleted_at IS NULL").
		Select("testimonials.id, testimonials.nickname, COALESCE(projects.name, '') AS project_name").
		Order("testimonials.sort_order asc, testimonials.id asc")
	if filter.Page > 0 && filter.PerPage > 0 {
		offset := (filter.Page - 1) * filter.PerPage
		q = q.Offset(offset).Limit(filter.PerPage)
	}

	if err := q.Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *TestimonialRepo) Create(t *model.Testimonial) error {
	return r.db.Create(t).Error
}

// Update 按项目和评价编号更新展示字段。
func (r *TestimonialRepo) Update(projectID uint64, t *model.Testimonial) error {
	return updateProjectItem(r.db, &projectID, t.ID, t)
}

// Delete 仅删除指定项目的评价。
func (r *TestimonialRepo) Delete(projectID, id uint64) error {
	return deleteProjectItem(r.db, projectID, id, &model.Testimonial{})
}

// DeleteByProjectID deletes all testimonials belonging to a project.
func (r *TestimonialRepo) DeleteByProjectID(projectID uint64) error {
	return r.db.Unscoped().Where("project_id = ?", projectID).Delete(&model.Testimonial{}).Error
}

// FindAllAvatarURLs returns non-empty avatar_url values referencing /uploads/ (unscoped).
func (r *TestimonialRepo) FindAllAvatarURLs() ([]string, error) {
	var urls []string
	err := r.db.Unscoped().Model(&model.Testimonial{}).
		Where("avatar_url LIKE ?", "%/uploads/%").
		Pluck("avatar_url", &urls).Error
	return urls, err
}
