package repository

import (
	"fmt"
	"time"

	"mygo-immigration/backend/internal/model"

	"gorm.io/gorm"
)

type CaseRepo struct {
	db *gorm.DB
}

const CaseSummaryLength = 80

const casePreviewColumns = "id, slug, project_id, name, country_from, photo_url"

// 纯文本只需前 80 个字符。首段含标签、实体或需归并的空白时由服务层提取，
// 避免在超长标签或图片地址中间截断，也无需逐条补查正文。
var caseCardColumns = casePreviewColumns + fmt.Sprintf(
	", CASE WHEN LEFT(content, %[1]d) REGEXP '[<&[:space:]]' THEN content ELSE LEFT(content, %[1]d) END AS content",
	CaseSummaryLength,
)

func (r *CaseRepo) withProject(public bool) *gorm.DB {
	q := r.db.Model(&model.Case{})
	if !public {
		return q.Preload("Project")
	}
	return q.Where(publicProjectAssociation).Preload("Project", func(db *gorm.DB) *gorm.DB {
		return db.Where("status = 1").Select(projectLinkColumns)
	})
}

// FindByID 读取待编辑的案例，只有独立案例入口不限制项目。
func (r *CaseRepo) FindByID(projectID *uint64, id uint64) (*model.Case, error) {
	var c model.Case
	q := r.withProject(false)
	if projectID != nil {
		q = q.Where("project_id = ?", *projectID)
	}
	err := q.First(&c, id).Error
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (r *CaseRepo) FindBySlug(slug string) (*model.Case, error) {
	var c model.Case
	err := r.withProject(true).
		Select(casePreviewColumns+", investment_amount, processing_period, content, created_at, updated_at").
		Where("slug = ?", slug).First(&c).Error
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (r *CaseRepo) FindByIDs(ids []uint64, public bool) ([]model.Case, error) {
	var cases []model.Case
	q := r.withProject(public).Where("id IN ?", ids)
	if public {
		q = q.Select(caseCardColumns)
	}
	err := q.Find(&cases).Error
	if err != nil {
		return nil, err
	}
	return cases, nil
}

func filterCases(q *gorm.DB, filter CaseFilter) *gorm.DB {
	if filter.ProjectID != nil {
		q = q.Where("project_id = ?", *filter.ProjectID)
	}
	if filter.CountryFrom != "" {
		q = q.Where("country_from = ?", filter.CountryFrom)
	}
	if filter.Name != "" {
		q = q.Where("name LIKE ?", "%"+filter.Name+"%")
	}
	return q
}

func (r *CaseRepo) FindAll(filter CaseFilter) ([]model.Case, int64, error) {
	q := filterCases(r.withProject(filter.Public), filter)
	if filter.Public {
		q = q.Select(caseCardColumns + ", created_at, updated_at")
	}
	return findPinnedList[model.Case](q, filter.Page, filter.PerPage)
}

func (r *CaseRepo) FindOptions(filter CaseFilter) ([]CaseOptionRow, int64, error) {
	q := filterCases(r.db.Model(&model.Case{}), filter).Select("id", "name")
	return findPinnedList[CaseOptionRow](q, filter.Page, filter.PerPage)
}

func (r *CaseRepo) Create(c *model.Case) error {
	return r.db.Create(c).Error
}

// Update 写入时重新限定项目，避免读取后案例已被其他编辑转属。
func (r *CaseRepo) Update(projectID *uint64, c *model.Case) error {
	return updateProjectItem(r.db, projectID, c.ID, c)
}

// Delete 区分项目内删除和独立案例删除，保留后者按案例编号操作的契约。
func (r *CaseRepo) Delete(projectID *uint64, id uint64) error {
	if projectID != nil {
		return deleteProjectItem(r.db, *projectID, id, &model.Case{})
	}
	return r.db.Unscoped().Delete(&model.Case{}, id).Error
}

// DeleteByProjectID 在项目删除事务中硬删除其全部案例。
func (r *CaseRepo) DeleteByProjectID(projectID uint64) error {
	return r.db.Unscoped().Where("project_id = ?", projectID).Delete(&model.Case{}).Error
}

func (r *CaseRepo) Count() (int64, error) {
	return CountByModel[model.Case](r.db)
}

// FindAllPhotoURLs returns non-empty photo_url values referencing /uploads/ (unscoped).
func (r *CaseRepo) FindAllPhotoURLs() ([]string, error) {
	return PluckUploadsByColumn[model.Case](r.db, "photo_url")
}

// FindAllContents returns content values that contain /uploads/ references (unscoped).
func (r *CaseRepo) FindAllContents() ([]string, error) {
	return PluckUploadsByColumn[model.Case](r.db, "content")
}

func (r *CaseRepo) CountByRange(start, end time.Time) (int64, error) {
	var c int64
	err := r.db.Model(&model.Case{}).Where("created_at >= ? AND created_at < ?", start, end).Count(&c).Error
	return c, err
}
